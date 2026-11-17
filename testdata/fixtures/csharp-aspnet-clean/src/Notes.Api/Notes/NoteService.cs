using Microsoft.EntityFrameworkCore;
using Notes.Api.Data;
using Notes.Api.Errors;

namespace Notes.Api.Notes;

/// <summary>Reads and writes the caller's own notes.</summary>
public sealed class NoteService(NotesDb db, TimeProvider clock)
{
    public async Task<IReadOnlyList<NoteResponse>> ListAsync(string ownerId, int page, int pageSize, CancellationToken ct)
    {
        var size = Math.Clamp(pageSize, 1, NoteLimits.MaxPageSize);
        var skip = (Math.Max(page, 1) - 1) * size;
        return await db.Notes.AsNoTracking()
            .Where(n => n.OwnerId == ownerId)
            .OrderBy(n => n.CreatedAt).ThenBy(n => n.Id)
            .Skip(skip).Take(size)
            .Select(n => new NoteResponse(n.Id, n.Title, n.Body, n.CreatedAt))
            .ToListAsync(ct);
    }

    public async Task<NoteResponse> GetAsync(string ownerId, Guid id, CancellationToken ct)
    {
        var note = await db.Notes.AsNoTracking()
            .Where(n => n.OwnerId == ownerId && n.Id == id)
            .Select(n => new NoteResponse(n.Id, n.Title, n.Body, n.CreatedAt))
            .FirstOrDefaultAsync(ct);
        return note ?? throw new NotFoundException($"Note {id} was not found.");
    }

    public async Task<NoteResponse> CreateAsync(string ownerId, NoteRequest request, CancellationToken ct)
    {
        ArgumentNullException.ThrowIfNull(request);
        var note = new Note
        {
            Id = Guid.CreateVersion7(),
            OwnerId = ownerId,
            Title = request.Title,
            Body = request.Body,
            CreatedAt = clock.GetUtcNow(),
        };
        db.Notes.Add(note);
        await db.SaveChangesAsync(ct);
        return new NoteResponse(note.Id, note.Title, note.Body, note.CreatedAt);
    }

    public async Task DeleteAsync(string ownerId, Guid id, CancellationToken ct)
    {
        var deleted = await db.Notes.Where(n => n.OwnerId == ownerId && n.Id == id).ExecuteDeleteAsync(ct);
        if (deleted == 0)
        {
            throw new NotFoundException($"Note {id} was not found.");
        }
    }
}
