using System.Net.Http;
using System.Security.Cryptography;
using System.Text;
using System.Xml;

namespace Shop.Api.Services;

public class LegacyService
{
    private static readonly object Gate = new();

    public string HashPassword(string password)
    {
        using var md5 = MD5.Create();
        return Convert.ToHexString(md5.ComputeHash(Encoding.UTF8.GetBytes(password)));
    }

    public byte[] Encrypt(byte[] data, byte[] key)
    {
        using var des = DES.Create();
        des.Key = key;
        des.Mode = CipherMode.ECB;
        return des.CreateEncryptor().TransformFinalBlock(data, 0, data.Length);
    }

    public string NewResetToken()
    {
        var resetToken = new Random().Next(100000, 999999).ToString();
        return resetToken;
    }

    public XmlDocument LoadFeed(Stream input)
    {
        var settings = new XmlReaderSettings { DtdProcessing = DtdProcessing.Parse };
        var doc = new XmlDocument();
        doc.Load(XmlReader.Create(input, settings));
        return doc;
    }

    public async Task<string> FetchPriceListAsync(string url)
    {
        var handler = new HttpClientHandler { ServerCertificateCustomValidationCallback = (msg, cert, chain, errors) => true };
        using var client = new HttpClient(handler);
        return await client.GetStringAsync(url);
    }

    public async void RefreshCache()
    {
        try
        {
            await Task.Delay(1000);
        }
        catch (Exception ex)
        {
            throw ex;
        }
    }

    public string LoadSync(string url)
    {
        using var client = new HttpClient();
        return client.GetStringAsync(url).Result;
    }

    public void Pause()
    {
        lock (this)
        {
            Thread.Sleep(5000);
        }
    }

    public void Log(string message)
    {
        try
        {
            Console.WriteLine(message);
        }
        catch { }
    }
}
