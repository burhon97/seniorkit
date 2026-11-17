using System.ComponentModel.DataAnnotations;

namespace Notes.Api;

/// <summary>Token validation settings, bound from the "Jwt" section.</summary>
public sealed class JwtOptions
{
    public const string Section = "Jwt";

    [Required]
    public string Issuer { get; init; } = "";

    [Required]
    public string Audience { get; init; } = "";

    [Required, MinLength(32)]
    public string Key { get; init; } = "";
}
