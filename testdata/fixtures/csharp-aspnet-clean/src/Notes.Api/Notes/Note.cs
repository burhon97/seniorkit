namespace Notes.Api.Notes;

/// <summary>A note owned by one user.</summary>
public sealed class Note
{
    public Guid Id { get; init; }

    public required string OwnerId { get; init; }

    public required string Title { get; set; }

    public required string Body { get; set; }

    public DateTimeOffset CreatedAt { get; init; }
}

/// <summary>Field limits shared by the model and the request DTOs.</summary>
public static class NoteLimits
{
    public const int TitleLength = 200;
    public const int BodyLength = 10_000;
    public const int MaxPageSize = 100;
}
