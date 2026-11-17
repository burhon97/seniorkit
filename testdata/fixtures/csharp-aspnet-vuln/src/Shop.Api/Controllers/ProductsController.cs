using Dapper;
using Microsoft.AspNetCore.Mvc;
using Microsoft.Data.SqlClient;
using Shop.Api.Data;

namespace Shop.Api.Controllers;

[ApiController]
[Route("products")]
public class ProductsController : ControllerBase
{
    private readonly ShopDbContext _db;
    private readonly IConfiguration _config;

    public ProductsController(ShopDbContext db, IConfiguration config)
    {
        _db = db;
        _config = config;
    }

    [HttpGet]
    public IActionResult Search(string q) => Ok(_db.Search(q));

    [HttpGet("by-category")]
    public IActionResult ByCategory(string category)
    {
        using var conn = new SqlConnection(_config.GetConnectionString("Shop"));
        var rows = conn.Query<Product>("SELECT * FROM Products WHERE Category = '" + category + "'");
        return Ok(rows);
    }

    [HttpPost("upload")]
    public async Task<IActionResult> Upload(IFormFile file)
    {
        var target = Path.Combine("/var/shop/uploads", file.FileName);
        using var stream = System.IO.File.Create(target);
        await file.CopyToAsync(stream);
        return Ok();
    }

    [HttpGet("login-done")]
    public IActionResult LoginDone(string returnUrl) => Redirect(returnUrl);

    [IgnoreAntiforgeryToken]
    [HttpPost("import")]
    public IActionResult Import([FromBody] string payload)
    {
        var settings = new Newtonsoft.Json.JsonSerializerSettings { TypeNameHandling = Newtonsoft.Json.TypeNameHandling.All };
        var products = Newtonsoft.Json.JsonConvert.DeserializeObject<List<Product>>(payload, settings);
        return Ok(products?.Count);
    }

    [HttpGet("report")]
    public IActionResult Report(string name)
    {
        var info = new System.Diagnostics.ProcessStartInfo { FileName = "/bin/sh", Arguments = "-c \"./report.sh " + name + "\"" };
        System.Diagnostics.Process.Start(info);
        return Accepted();
    }

    [HttpGet("{id}/description")]
    public ContentResult Description(int id)
    {
        var product = _db.Products.Find(id);
        return Content(product?.Name ?? "", "text/html");
    }
}
