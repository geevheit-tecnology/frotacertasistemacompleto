<?php

namespace App\Http\Controllers\Api;

use App\Http\Controllers\Controller;
use App\Models\Contract;
use App\Support\Auditor;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;

class ContractController extends Controller
{
    public function index(Request $request): JsonResponse
    {
        return response()->json(Contract::query()->tenant($request->user()->company_id, $request->user()->branch_id)->orderBy('ends_at')->paginate(25));
    }

    public function store(Request $request, Auditor $auditor): JsonResponse
    {
        $data = $this->validatedData($request);
        $contract = Contract::create($data + [
            'group_id' => $request->user()->group_id,
            'company_id' => $request->user()->company_id,
            'branch_id' => $request->user()->branch_id,
        ]);
        $auditor->recordCreated($request, $contract, 'api.v1.contracts.store');
        return response()->json($contract, 201);
    }

    public function show(Request $request, string $contract): JsonResponse
    {
        return response()->json($this->findScoped($request, $contract));
    }

    public function update(Request $request, Auditor $auditor, string $contract): JsonResponse
    {
        $model = $this->findScoped($request, $contract);
        $before = $model->toArray();
        $model->fill($this->validatedData($request, true));
        $model->save();
        $auditor->recordUpdated($request, $model, $before, 'api.v1.contracts.update');
        return response()->json($model);
    }

    public function destroy(Request $request, Auditor $auditor, string $contract): JsonResponse
    {
        $model = $this->findScoped($request, $contract);
        $before = $model->toArray();
        $model->delete();
        $auditor->recordDeleted($request, $model, $before, 'api.v1.contracts.destroy');
        return response()->json(status: 204);
    }

    private function findScoped(Request $request, string $id): Contract
    {
        return Contract::query()->tenant($request->user()->company_id, $request->user()->branch_id)->whereKey($id)->firstOrFail();
    }

    /**
     * @return array<string, mixed>
     */
    private function validatedData(Request $request, bool $partial = false): array
    {
        return $request->validate([
            'supplier_id' => ['nullable', 'uuid'],
            'number' => [$partial ? 'sometimes' : 'required', 'string', 'max:80'],
            'type' => [$partial ? 'sometimes' : 'required', 'string', 'max:80'],
            'starts_at' => ['nullable', 'date'],
            'ends_at' => ['nullable', 'date'],
            'amount' => ['nullable', 'numeric', 'min:0'],
            'status' => ['nullable', 'string', 'max:32'],
            'file_path' => ['nullable', 'string', 'max:500'],
        ]);
    }
}
