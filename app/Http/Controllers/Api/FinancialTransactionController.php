<?php

namespace App\Http\Controllers\Api;

use App\Http\Controllers\Controller;
use App\Models\FinancialTransaction;
use App\Support\Auditor;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;

class FinancialTransactionController extends Controller
{
    public function index(Request $request): JsonResponse
    {
        $data = $request->validate(['status' => ['nullable', 'string', 'max:32'], 'vehicle_id' => ['nullable', 'uuid']]);
        $query = FinancialTransaction::query()->tenant($request->user()->company_id, $request->user()->branch_id);
        if (isset($data['status'])) $query->where('status', $data['status']);
        if (isset($data['vehicle_id'])) $query->where('vehicle_id', $data['vehicle_id']);
        return response()->json($query->latest()->paginate(25));
    }

    public function store(Request $request, Auditor $auditor): JsonResponse
    {
        $data = $this->validatedData($request);
        $model = FinancialTransaction::create($data + ['group_id' => $request->user()->group_id, 'company_id' => $request->user()->company_id, 'branch_id' => $request->user()->branch_id]);
        $auditor->recordCreated($request, $model, 'api.v1.financial-transactions.store');
        return response()->json($model, 201);
    }

    public function show(Request $request, string $financialTransaction): JsonResponse
    {
        return response()->json($this->findScoped($request, $financialTransaction));
    }

    public function update(Request $request, Auditor $auditor, string $financialTransaction): JsonResponse
    {
        $model = $this->findScoped($request, $financialTransaction);
        $before = $model->toArray();
        $model->fill($this->validatedData($request, true));
        $model->save();
        $auditor->recordUpdated($request, $model, $before, 'api.v1.financial-transactions.update');
        return response()->json($model);
    }

    public function destroy(Request $request, Auditor $auditor, string $financialTransaction): JsonResponse
    {
        $model = $this->findScoped($request, $financialTransaction);
        $before = $model->toArray();
        $model->delete();
        $auditor->recordDeleted($request, $model, $before, 'api.v1.financial-transactions.destroy');
        return response()->json(status: 204);
    }

    private function findScoped(Request $request, string $id): FinancialTransaction
    {
        return FinancialTransaction::query()->tenant($request->user()->company_id, $request->user()->branch_id)->whereKey($id)->firstOrFail();
    }

    /**
     * @return array<string, mixed>
     */
    private function validatedData(Request $request, bool $partial = false): array
    {
        return $request->validate([
            'vehicle_id' => ['nullable', 'uuid'],
            'work_order_id' => ['nullable', 'uuid'],
            'supplier_id' => ['nullable', 'uuid'],
            'cost_center_id' => ['nullable', 'uuid'],
            'type' => [$partial ? 'sometimes' : 'required', 'string', 'max:20'],
            'category' => [$partial ? 'sometimes' : 'required', 'string', 'max:80'],
            'description' => ['nullable', 'string', 'max:1000'],
            'amount' => [$partial ? 'sometimes' : 'required', 'numeric', 'min:0'],
            'due_at' => ['nullable', 'date'],
            'paid_at' => ['nullable', 'date'],
            'status' => ['nullable', 'string', 'max:32'],
            'origin' => ['nullable', 'string', 'max:120'],
        ]);
    }
}
