<?php

namespace App\Http\Controllers\Api;

use App\Http\Controllers\Controller;
use App\Models\CostCenter;
use App\Support\Auditor;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;

class CostCenterController extends Controller
{
    public function index(Request $request): JsonResponse
    {
        return response()->json(CostCenter::query()->tenant($request->user()->company_id, $request->user()->branch_id)->orderBy('name')->paginate(25));
    }

    public function store(Request $request, Auditor $auditor): JsonResponse
    {
        $data = $this->validatedData($request);
        $model = CostCenter::create($data + ['group_id' => $request->user()->group_id, 'company_id' => $request->user()->company_id, 'branch_id' => $request->user()->branch_id]);
        $auditor->recordCreated($request, $model, 'api.v1.cost-centers.store');
        return response()->json($model, 201);
    }

    public function show(Request $request, string $costCenter): JsonResponse
    {
        return response()->json($this->findScoped($request, $costCenter));
    }

    public function update(Request $request, Auditor $auditor, string $costCenter): JsonResponse
    {
        $model = $this->findScoped($request, $costCenter);
        $before = $model->toArray();
        $model->fill($this->validatedData($request, true));
        $model->save();
        $auditor->recordUpdated($request, $model, $before, 'api.v1.cost-centers.update');
        return response()->json($model);
    }

    public function destroy(Request $request, Auditor $auditor, string $costCenter): JsonResponse
    {
        $model = $this->findScoped($request, $costCenter);
        $before = $model->toArray();
        $model->delete();
        $auditor->recordDeleted($request, $model, $before, 'api.v1.cost-centers.destroy');
        return response()->json(status: 204);
    }

    private function findScoped(Request $request, string $id): CostCenter
    {
        return CostCenter::query()->tenant($request->user()->company_id, $request->user()->branch_id)->whereKey($id)->firstOrFail();
    }

    /**
     * @return array<string, mixed>
     */
    private function validatedData(Request $request, bool $partial = false): array
    {
        return $request->validate([
            'name' => [$partial ? 'sometimes' : 'required', 'string', 'max:160'],
            'code' => ['nullable', 'string', 'max:40'],
            'status' => ['nullable', 'string', 'max:32'],
        ]);
    }
}
