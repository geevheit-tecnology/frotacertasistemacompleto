<?php

namespace App\Http\Controllers\Api;

use App\Http\Controllers\Api\Concerns\ScopesVehicles;
use App\Http\Controllers\Controller;
use App\Models\TelematicsEvent;
use App\Support\Auditor;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;

class TelematicsEventController extends Controller
{
    use ScopesVehicles;

    public function index(Request $request): JsonResponse
    {
        return response()->json(TelematicsEvent::query()->tenant($request->user()->company_id, $request->user()->branch_id)->latest('recorded_at')->paginate(25));
    }

    public function store(Request $request, Auditor $auditor): JsonResponse
    {
        $data = $this->validatedData($request);
        $vehicle = $this->findVehicle($request, $data['vehicle_id']);
        $event = TelematicsEvent::create($data + [
            'group_id' => $request->user()->group_id,
            'company_id' => $request->user()->company_id,
            'branch_id' => $vehicle->branch_id,
        ]);
        $auditor->recordCreated($request, $event, 'api.v1.telematics-events.store');
        return response()->json($event, 201);
    }

    public function show(Request $request, string $telematicsEvent): JsonResponse
    {
        return response()->json($this->findScoped($request, $telematicsEvent));
    }

    public function update(Request $request, Auditor $auditor, string $telematicsEvent): JsonResponse
    {
        $model = $this->findScoped($request, $telematicsEvent);
        $before = $model->toArray();
        $data = $this->validatedData($request, true);
        if (isset($data['vehicle_id'])) {
            $data['branch_id'] = $this->findVehicle($request, $data['vehicle_id'])->branch_id;
        }
        $model->fill($data);
        $model->save();
        $auditor->recordUpdated($request, $model, $before, 'api.v1.telematics-events.update');
        return response()->json($model);
    }

    public function destroy(Request $request, Auditor $auditor, string $telematicsEvent): JsonResponse
    {
        $model = $this->findScoped($request, $telematicsEvent);
        $before = $model->toArray();
        $model->delete();
        $auditor->recordDeleted($request, $model, $before, 'api.v1.telematics-events.destroy');
        return response()->json(status: 204);
    }

    private function findScoped(Request $request, string $id): TelematicsEvent
    {
        return TelematicsEvent::query()->tenant($request->user()->company_id, $request->user()->branch_id)->whereKey($id)->firstOrFail();
    }

    /**
     * @return array<string, mixed>
     */
    private function validatedData(Request $request, bool $partial = false): array
    {
        return $request->validate([
            'vehicle_id' => [$partial ? 'sometimes' : 'required', 'uuid'],
            'recorded_at' => [$partial ? 'sometimes' : 'required', 'date'],
            'latitude' => ['nullable', 'numeric', 'between:-90,90'],
            'longitude' => ['nullable', 'numeric', 'between:-180,180'],
            'odometer_km' => ['nullable', 'integer', 'min:0'],
            'hourmeter' => ['nullable', 'numeric', 'min:0'],
            'speed_kmh' => ['nullable', 'numeric', 'min:0'],
            'source' => ['nullable', 'string', 'max:80'],
            'payload' => ['nullable', 'array'],
        ]);
    }
}
