<?php

namespace App\Http\Controllers\Api;

use App\Http\Controllers\Api\Concerns\ScopesVehicles;
use App\Http\Controllers\Controller;
use App\Models\Fine;
use App\Support\Auditor;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;

class FineController extends Controller
{
    use ScopesVehicles;

    public function index(Request $request): JsonResponse
    {
        return response()->json(Fine::query()->tenant($request->user()->company_id, $request->user()->branch_id)->orderBy('due_at')->paginate(25));
    }

    public function store(Request $request, Auditor $auditor): JsonResponse
    {
        $data = $this->validatedData($request);
        $vehicle = $this->findVehicle($request, $data['vehicle_id']);
        $fine = Fine::create($data + [
            'group_id' => $request->user()->group_id,
            'company_id' => $request->user()->company_id,
            'branch_id' => $vehicle->branch_id,
        ]);
        $auditor->recordCreated($request, $fine, 'api.v1.fines.store');
        return response()->json($fine, 201);
    }

    public function show(Request $request, string $fine): JsonResponse
    {
        return response()->json($this->findScoped($request, $fine));
    }

    public function update(Request $request, Auditor $auditor, string $fine): JsonResponse
    {
        $model = $this->findScoped($request, $fine);
        $before = $model->toArray();
        $data = $this->validatedData($request, true);
        if (isset($data['vehicle_id'])) {
            $data['branch_id'] = $this->findVehicle($request, $data['vehicle_id'])->branch_id;
        }
        $model->fill($data);
        $model->save();
        $auditor->recordUpdated($request, $model, $before, 'api.v1.fines.update');
        return response()->json($model);
    }

    public function destroy(Request $request, Auditor $auditor, string $fine): JsonResponse
    {
        $model = $this->findScoped($request, $fine);
        $before = $model->toArray();
        $model->delete();
        $auditor->recordDeleted($request, $model, $before, 'api.v1.fines.destroy');
        return response()->json(status: 204);
    }

    private function findScoped(Request $request, string $id): Fine
    {
        return Fine::query()->tenant($request->user()->company_id, $request->user()->branch_id)->whereKey($id)->firstOrFail();
    }

    /**
     * @return array<string, mixed>
     */
    private function validatedData(Request $request, bool $partial = false): array
    {
        return $request->validate([
            'vehicle_id' => [$partial ? 'sometimes' : 'required', 'uuid'],
            'driver_id' => ['nullable', 'uuid'],
            'notice_number' => [$partial ? 'sometimes' : 'required', 'string', 'max:120'],
            'occurred_at' => [$partial ? 'sometimes' : 'required', 'date'],
            'due_at' => ['nullable', 'date'],
            'amount' => ['nullable', 'numeric', 'min:0'],
            'status' => ['nullable', 'string', 'max:32'],
            'description' => ['nullable', 'string', 'max:5000'],
            'file_path' => ['nullable', 'string', 'max:500'],
        ]);
    }
}
