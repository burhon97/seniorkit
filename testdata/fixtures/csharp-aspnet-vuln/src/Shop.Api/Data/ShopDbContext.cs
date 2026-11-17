using Microsoft.EntityFrameworkCore;

namespace Shop.Api.Data;

public class ShopDbContext : DbContext
{
    public ShopDbContext(DbContextOptions<ShopDbContext> options) : base(options) { }

    public DbSet<Product> Products => Set<Product>();

    public List<Product> Search(string term)
    {
        return Products.FromSqlRaw($"SELECT * FROM Products WHERE Name LIKE '%{term}%'").ToList();
    }
}

public class Product
{
    public int Id { get; set; }
    public string Name { get; set; } = "";
    public decimal Price { get; set; }
}
