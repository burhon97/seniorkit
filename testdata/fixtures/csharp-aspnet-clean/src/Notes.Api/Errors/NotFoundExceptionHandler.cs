using Microsoft.AspNetCore.Diagnostics;

namespace Notes.Api.Errors;

/// <summary>Maps <see cref="NotFoundException"/> to a 404 problem response.</summary>
internal sealed class NotFoundExceptionHandler(IProblemDetailsService problems) : IExceptionHandler
{
    public async ValueTask<bool> TryHandleAsync(HttpContext httpContext, Exception exception, CancellationToken cancellationToken)
    {
        if (exception is not NotFoundException)
        {
            return false;
        }

        httpContext.Response.StatusCode = StatusCodes.Status404NotFound;
        return await problems.TryWriteAsync(new ProblemDetailsContext
        {
            HttpContext = httpContext,
            Exception = exception,
            ProblemDetails = { Title = "Not found", Status = StatusCodes.Status404NotFound },
        });
    }
}
