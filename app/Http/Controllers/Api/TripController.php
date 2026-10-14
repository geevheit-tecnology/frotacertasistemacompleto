<?php

namespace App\Http\Controllers\Api;

use App\Http\Controllers\Api\Concerns\ScopesVehicles;
use App\Http\Controllers\Controller;
use App\Models\Trip;
use App\Support\Auditor;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;

class TripController extends Controller
{
    use ScopesVehicles;

    public function index(Request $request): JsonResponse
    {
        return response()->json(Trip::query()->tenant($request->user()->company_id, $request->user()->branch_id)->orderBy('starts_at')->paginate(25));
    }

    public function store(Request $request, Auditor $auditor): JsonResponse
    {
        $data = $this->validatedData($request);
        $vehicle = $this->findVehicle($request, $data['vehicle_id']);
        $trip = Trip::create($data + [
            'group_id' => $request->user()->group_id,
            'company_id' => $request->user()->company_id,
            'branch_id' => $vehicle->branch_id,
        ]);
        $auditor->recordCreated($request, $trip, 'api.v1.trips.store');
        return response()->json($trip, 201);
    }

    public function show(Request $request, string $trip): JsonResponse
    {
        return response()->json($this->findScoped($request, $trip));
    }

    public function update(Request $request, Auditor $auditor, string $trip): JsonResponse
    {
        $model = $this->findScoped($request, $trip);
        $before = $model->toArray();
        $data = $this->validatedData($request, true);
        if (isset($data['vehicle_id'])) {
            $data['branch_id'] = $this->findVehicle($request, $data['vehicle_id'])->branch_id;
        }
        $model->fill($data);
        $model->save();
        $auditor->recordUpdated($request, $model, $before, 'api.v1.trips.update');
        return response()->json($model);
    }

    public function destroy(Request $request, Auditor $auditor, string $trip): JsonResponse
    {
        $model = $this->findScoped($request, $trip);
        $before = $model->toArray();
        $model->delete();
        $auditor->recordDeleted($request, $model, $before, 'api.v1.trips.destroy');
        return response()->json(status: 204);
    }

    private function findScoped(Request $request, string $id): Trip
    {
        return Trip::query()->tenant($request->user()->company_id, $request->user()->branch_id)->whereKey($id)->firstOrFail();
    }

    /**
     * @return array<string, mixed>
     */
    private function validatedData(Request $request, bool $partial = false): array
    {
        return $request->validate([
            'vehicle_id' => [$partial ? 'sometimes' : 'required', 'uuid'],
            'driver_id' => ['nullable', 'uuid'],
            'origin' => [$partial ? 'sometimes' : 'required', 'string', 'max:160'],
            'destination' => [$partial ? 'sometimes' : 'required', 'string', 'max:160'],
            'starts_at' => [$partial ? 'sometimes' : 'required', 'date'],
            'ends_at' => ['nullable', 'date'],
            'status' => ['nullable', 'string', 'max:32'],
            'metadata' => ['nullable', 'array'],
        ]);
    }
}
