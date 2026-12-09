using System.Net;
using System.Net.Http.Headers;
using System.Net.Http.Json;
using System.Security.Cryptography.X509Certificates;
using System.Text.Json;
using System.Text.RegularExpressions;
using Microsoft.Extensions.AI;

sealed class ProjectModel : IChatClient
{
    readonly HttpClient http;
    readonly Uri endpoint;
    readonly string model;
    readonly string tokenFile;
    static string Setting(string key) => Environment.GetEnvironmentVariable(key)
        ?? throw new InvalidOperationException("Missing project model configuration");

    public ProjectModel()
    {
        var origin = new Uri(Setting("PARADISE_MODEL_GATEWAY"), UriKind.Absolute);
        bool local = IPAddress.TryParse(origin.Host, out var ip) && IPAddress.IsLoopback(ip);
        bool cluster = Regex.IsMatch(origin.Host, @"^[a-z0-9-]+\.[a-z0-9-]+\.svc$");
        if ((!local && !cluster) || !(origin.Scheme == "https" || local && origin.Scheme == "http")
            || origin.UserInfo != "" || origin.Query != "" || origin.Fragment != ""
            || !Regex.IsMatch(origin.AbsolutePath, @"^/v1/projects/[a-z0-9-]+/model/v1$"))
            throw new InvalidOperationException("Invalid project model gateway");
        endpoint = new Uri(origin.AbsoluteUri + "/chat/completions");
        model = Setting("PARADISE_MODEL");
        tokenFile = Setting("PARADISE_MODEL_TOKEN_FILE");
        var transport = new SocketsHttpHandler { AllowAutoRedirect = false, UseProxy = false };
        if (Environment.GetEnvironmentVariable("PARADISE_MODEL_CA") is { Length: > 0 } ca)
        {
            var policy = new X509ChainPolicy { TrustMode = X509ChainTrustMode.CustomRootTrust };
            policy.CustomTrustStore.ImportFromPemFile(ca);
            transport.SslOptions.CertificateChainPolicy = policy;
        }
        http = new HttpClient(transport) { Timeout = TimeSpan.FromSeconds(90), MaxResponseContentBufferSize = 65536 };
    }

    public async Task<ChatResponse> GetResponseAsync(IEnumerable<ChatMessage> messages,
        ChatOptions? options = null, CancellationToken cancellationToken = default)
    {
        var turns = new List<object> { new { role = "system", content = "Return JSON with one string field named value." } };
        foreach (var message in messages)
        {
            if (message.Role != ChatRole.User && message.Role != ChatRole.Assistant)
                throw new InvalidDataException("Unsupported model turn");
            turns.Add(new { role = message.Role.Value, content = message.Text });
        }
        using var request = new HttpRequestMessage(HttpMethod.Post, endpoint);
        string credential = (await File.ReadAllTextAsync(tokenFile, cancellationToken)).Trim();
        if (credential.Length == 0) throw new InvalidDataException("Missing model credential");
        request.Headers.Authorization = new AuthenticationHeaderValue("Bearer", credential);
        request.Content = JsonContent.Create(new { model, max_tokens = 128, temperature = 0, messages = turns });
        // The gateway accepts a bounded Content-Length request.
        await request.Content.LoadIntoBufferAsync(65536);
        using var response = await http.SendAsync(request, cancellationToken);
        response.EnsureSuccessStatusCode();
        using var body = JsonDocument.Parse(await response.Content.ReadAsByteArrayAsync(cancellationToken));
        var text = body.RootElement.GetProperty("choices")[0].GetProperty("message").GetProperty("content").GetString();
        return new ChatResponse(new ChatMessage(ChatRole.Assistant, text ?? throw new InvalidDataException()));
    }

    public IAsyncEnumerable<ChatResponseUpdate> GetStreamingResponseAsync(IEnumerable<ChatMessage> messages,
        ChatOptions? options = null, CancellationToken cancellationToken = default) => throw new NotSupportedException();
    public object? GetService(Type type, object? serviceKey = null) =>
        serviceKey == null && type.IsInstanceOfType(this) ? this : null;
    public void Dispose() => http.Dispose();
}
