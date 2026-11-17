using Microsoft.EntityFrameworkCore;
using Notes.Api.Notes;

namespace Notes.Api.Data;

/// <summary>The notes database.</summary>
public sealed class NotesDb(DbContextOptions<NotesDb> options) : DbContext(options)
{
    public DbSet<Note> Notes => Set<Note>();

    protected override void OnModelCreating(ModelBuilder modelBuilder)
    {
        ArgumentNullException.ThrowIfNull(modelBuilder);
        modelBuilder.Entity<Note>(note =>
        {
            note.HasKey(n => n.Id);
            note.Property(n => n.OwnerId).HasMaxLength(64).IsRequired();
            note.Property(n => n.Title).HasMaxLength(NoteLimits.TitleLength).IsRequired();
            note.Property(n => n.Body).HasMaxLength(NoteLimits.BodyLength).IsRequired();
            note.HasIndex(n => n.OwnerId);
        });
    }
}
