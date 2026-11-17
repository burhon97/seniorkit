using System.ComponentModel.DataAnnotations;

namespace Notes.Api.Notes;

/// <summary>The body of a create or update request.</summary>
public sealed record NoteRequest(
    [property: Required, StringLength(NoteLimits.TitleLength, MinimumLength = 1)] string Title,
    [property: Required, StringLength(NoteLimits.BodyLength)] string Body);

/// <summary>A note as returned to its owner.</summary>
public sealed record NoteResponse(Guid Id, string Title, string Body, DateTimeOffset CreatedAt);
