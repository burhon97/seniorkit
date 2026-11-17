<?php

declare(strict_types=1);

namespace App\Http\Controllers\Api;

use App\Http\Requests\StoreNoteRequest;
use App\Http\Resources\NoteResource;
use App\Models\Note;
use Illuminate\Http\Request;
use Illuminate\Http\Resources\Json\AnonymousResourceCollection;
use Illuminate\Http\Response;
use Illuminate\Routing\Controller;

class NoteController extends Controller
{
    public function index(Request $request): AnonymousResourceCollection
    {
        return NoteResource::collection($request->user()->notes()->latest()->paginate(20));
    }

    public function store(StoreNoteRequest $request): NoteResource
    {
        return new NoteResource($request->user()->notes()->create($request->validated()));
    }

    public function show(Note $note): NoteResource
    {
        $this->authorize('view', $note);

        return new NoteResource($note);
    }

    public function update(StoreNoteRequest $request, Note $note): NoteResource
    {
        $this->authorize('update', $note);
        $note->update($request->validated());

        return new NoteResource($note);
    }

    public function destroy(Note $note): Response
    {
        $this->authorize('delete', $note);
        $note->delete();

        return response()->noContent();
    }
}
