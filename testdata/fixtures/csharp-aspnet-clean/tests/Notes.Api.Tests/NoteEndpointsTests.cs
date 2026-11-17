using System.Net;
using System.Net.Http.Json;
using Notes.Api.Notes;

namespace Notes.Api.Tests;

public sealed class NoteEndpointsTests(NotesApiFactory factory) : IClassFixture<NotesApiFactory>
{
    private static readonly CancellationToken Ct = TestContext.Current.CancellationToken;

    [Fact]
    public async Task Create_ThenGet_ReturnsTheNote()
    {
        using var client = factory.ClientFor("alice");

        var created = await client.PostAsJsonAsync("/notes", new NoteRequest("Groceries", "Milk"), Ct);
        Assert.Equal(HttpStatusCode.Created, created.StatusCode);
        var note = await created.Content.ReadFromJsonAsync<NoteResponse>(Ct);

        var fetched = await client.GetFromJsonAsync<NoteResponse>($"/notes/{note!.Id}", Ct);
        Assert.Equal("Groceries", fetched!.Title);
    }

    [Fact]
    public async Task Create_WithEmptyTitle_ReturnsBadRequest()
    {
        using var client = factory.ClientFor("alice");

        var response = await client.PostAsJsonAsync("/notes", new NoteRequest("", "Body"), Ct);

        Assert.Equal(HttpStatusCode.BadRequest, response.StatusCode);
    }

    [Fact]
    public async Task Get_AnotherUsersNote_ReturnsNotFound()
    {
        using var alice = factory.ClientFor("alice");
        using var bob = factory.ClientFor("bob");
        var created = await alice.PostAsJsonAsync("/notes", new NoteRequest("Private", "Secret plans"), Ct);
        var note = await created.Content.ReadFromJsonAsync<NoteResponse>(Ct);

        var response = await bob.GetAsync(new Uri($"/notes/{note!.Id}", UriKind.Relative), Ct);

        Assert.Equal(HttpStatusCode.NotFound, response.StatusCode);
    }

    [Fact]
    public async Task List_WithoutToken_ReturnsUnauthorized()
    {
        using var client = factory.CreateClient();

        var response = await client.GetAsync(new Uri("/notes", UriKind.Relative), Ct);

        Assert.Equal(HttpStatusCode.Unauthorized, response.StatusCode);
    }
}
