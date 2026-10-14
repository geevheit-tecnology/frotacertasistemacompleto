<?php

namespace App\Http\Controllers\Api;

use App\Http\Controllers\Controller;
use App\Models\FinancialTransaction;
use App\Models\Invoice;
use App\Support\Auditor;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;

class InvoiceController extends Controller
{
    public function index(Request $request): JsonResponse
    {
        $data = $request->validate([
            'status' => ['nullable', 'string', 'max:32'],
            'vehicle_id' => ['nullable', 'uuid'],
        ]);
        $query = Invoice::query()->tenant($request->user()->company_id, $request->user()->branch_id);
        if (isset($data['status'])) {
            $query->where('status', $data['status']);
        }
        if (isset($data['vehicle_id'])) {
            $query->where('vehicle_id', $data['vehicle_id']);
        }

        return response()->json($query->latest('issued_at')->paginate(25));
    }

    public function store(Request $request, Auditor $auditor): JsonResponse
    {
        $data = $this->validatedData($request);
        $flags = $this->flagsFor($request, $data);

        $invoice = DB::transaction(function () use ($request, $auditor, $data, $flags): Invoice {
            $invoice = Invoice::create($data + [
                'group_id' => $request->user()->group_id,
                'company_id' => $request->user()->company_id,
                'branch_id' => $request->user()->branch_id,
                'flags' => $flags,
            ]);
            FinancialTransaction::create([
                'group_id' => $invoice->group_id,
                'company_id' => $invoice->company_id,
                'branch_id' => $invoice->branch_id,
                'vehicle_id' => $invoice->vehicle_id,
                'work_order_id' => $invoice->work_order_id,
                'supplier_id' => $invoice->supplier_id,
                'cost_center_id' => $invoice->cost_center_id,
                'type' => 'PAYABLE',
                'category' => $invoice->category,
                'description' => 'Nota fiscal '.$invoice->number,
                'amount' => $invoice->amount,
                'due_at' => $invoice->issued_at,
                'status' => 'OPEN',
                'origin' => 'invoice',
            ]);
            $auditor->recordCreated($request, $invoice, 'api.v1.invoices.store');

            return $invoice;
        });

        return response()->json($invoice, 201);
    }

    public function show(Request $request, string $invoice): JsonResponse
    {
        return response()->json($this->findScoped($request, $invoice));
    }

    public function update(Request $request, Auditor $auditor, string $invoice): JsonResponse
    {
        $model = $this->findScoped($request, $invoice);
        $before = $model->toArray();
        $data = $this->validatedData($request, true);
        $model->fill($data + ['flags' => $this->flagsFor($request, $data + $model->toArray(), $model->id)]);
        $model->save();
        $auditor->recordUpdated($request, $model, $before, 'api.v1.invoices.update');
        return response()->json($model);
    }

    public function destroy(Request $request, Auditor $auditor, string $invoice): JsonResponse
    {
        $model = $this->findScoped($request, $invoice);
        $before = $model->toArray();
        $model->delete();
        $auditor->recordDeleted($request, $model, $before, 'api.v1.invoices.destroy');
        return response()->json(status: 204);
    }

    private function findScoped(Request $request, string $id): Invoice
    {
        return Invoice::query()->tenant($request->user()->company_id, $request->user()->branch_id)->whereKey($id)->firstOrFail();
    }

    /**
     * @param array<string, mixed> $data
     * @return array<int, string>
     */
    private function flagsFor(Request $request, array $data, ?string $ignoreId = null): array
    {
        $flags = [];
        if (! isset($data['vehicle_id']) && ! isset($data['work_order_id'])) {
            $flags[] = 'MISSING_OPERATIONAL_LINK';
        }
        if (! isset($data['cost_center_id'])) {
            $flags[] = 'MISSING_COST_CENTER';
        }
        $duplicate = Invoice::query()
            ->tenant($request->user()->company_id, $request->user()->branch_id)
            ->where('number', $data['number'])
            ->where('series', $data['series'] ?? null)
            ->when($ignoreId, fn ($query, $ignoreId) => $query->whereKeyNot($ignoreId))
            ->exists();
        if ($duplicate) {
            $flags[] = 'POSSIBLE_DUPLICATE';
        }

        return $flags;
    }

    /**
     * @return array<string, mixed>
     */
    private function validatedData(Request $request, bool $partial = false): array
    {
        return $request->validate([
            'supplier_id' => ['nullable', 'uuid'],
            'vehicle_id' => ['nullable', 'uuid'],
            'work_order_id' => ['nullable', 'uuid'],
            'cost_center_id' => ['nullable', 'uuid'],
            'number' => [$partial ? 'sometimes' : 'required', 'string', 'max:80'],
            'series' => ['nullable', 'string', 'max:40'],
            'access_key' => ['nullable', 'string', 'max:80'],
            'issued_at' => [$partial ? 'sometimes' : 'required', 'date'],
            'amount' => [$partial ? 'sometimes' : 'required', 'numeric', 'min:0'],
            'category' => ['nullable', 'string', 'max:80'],
            'file_path' => ['nullable', 'string', 'max:500'],
            'status' => ['nullable', 'string', 'max:32'],
        ]);
    }
}
