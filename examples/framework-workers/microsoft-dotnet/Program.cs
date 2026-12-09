using System.Diagnostics;
using System.Net.Sockets;
using System.Text;
using System.Text.Json;
using Microsoft.Agents.AI;
using Microsoft.Extensions.AI;

class Worker
{
    static readonly string SocketPath = Environment.GetEnvironmentVariable("PARADISE_FRAMEWORK_SOCKET") ?? "/tmp/paradise-framework/worker.sock";

    static async Task<string> Line(StreamReader reader, CancellationToken ct)
    {
        var line = new StringBuilder();
        char[] next = new char[1];
        while (line.Length < 131072)
        {
            if (await reader.ReadAsync(next, ct) == 0) throw new EndOfStreamException();
            if (next[0] == '\n') return line.ToString();
            line.Append(next[0]);
        }
        throw new InvalidDataException("Framework request too large");
    }
    static Task Send(StreamWriter writer, object frame) => writer.WriteLineAsync(JsonSerializer.Serialize(frame));

    static async Task Handle(Socket peer)
    {
        using var stream = new NetworkStream(peer, ownsSocket: true);
        using var reader = new StreamReader(stream, new UTF8Encoding(false, true), false, leaveOpen: true);
        using var writer = new StreamWriter(stream, new UTF8Encoding(false), leaveOpen: true) { AutoFlush = true, NewLine = "\n" };
        using var stop = new CancellationTokenSource(TimeSpan.FromMinutes(5));
        try
        {
            using var frame = JsonDocument.Parse(await Line(reader, stop.Token));
            var req = frame.RootElement;
            if (req.GetProperty("version").GetString() != "paradise.framework/v1") throw new InvalidDataException();
            var input = req.GetProperty("input");
            if (input.TryGetProperty("requireApproval", out var review) && review.GetBoolean())
            {
                await Send(writer, new { type = "approval" });
                using var decision = JsonDocument.Parse(await Line(reader, stop.Token));
                if (!decision.RootElement.GetProperty("allow").GetBoolean()) return;
            }
            var turns = new List<ChatMessage>();
            string? previous = null;
            if (req.TryGetProperty("previous", out var prior))
            {
                previous = prior.GetProperty("value").GetString() ?? throw new InvalidDataException();
                turns.Add(new ChatMessage(ChatRole.Assistant, previous));
            }
            turns.Add(new ChatMessage(ChatRole.User, input.GetProperty("value").GetString() ?? throw new InvalidDataException()));
            using var model = new ProjectModel();
            AIAgent agent = new ChatClientAgent(model, name: "document_agent");
            var run = agent.RunAsync(turns, cancellationToken: stop.Token);
            var closed = reader.ReadAsync(new char[1].AsMemory(), stop.Token).AsTask();
            if (await Task.WhenAny(run, closed) == closed)
            {
                await stop.CancelAsync();
                try { await run; } catch (OperationCanceledException) { }
                return;
            }
            var reply = await run;
            using var result = JsonDocument.Parse(reply.Text);
            if (result.RootElement.EnumerateObject().Count() != 1) throw new InvalidDataException();
            string value = result.RootElement.GetProperty("value").GetString() ?? throw new InvalidDataException();
            if (value.Length > 8192) throw new InvalidDataException();
            await Send(writer, new { type = "output", data = value });
            var data = new Dictionary<string, string> { ["value"] = value };
            if (previous != null) data["previous"] = previous;
            await Send(writer, new { type = "result", data });
            await stop.CancelAsync();
        }
        catch (Exception)
        {
            try { await Send(writer, new { type = "failed" }); } catch (IOException) { }
        }
        finally { await stop.CancelAsync(); }
    }

    static async Task Accept(Socket server, CancellationToken ct)
    {
        using var capacity = new SemaphoreSlim(16);
        while (!ct.IsCancellationRequested)
        {
            await capacity.WaitAsync(ct);
            var peer = await server.AcceptAsync(ct);
            _ = Serve(peer);
        }
        async Task Serve(Socket peer)
        {
            try { await Handle(peer); } finally { capacity.Release(); }
        }
    }

    static async Task<int> Main(string[] args)
    {
        if (!OperatingSystem.IsLinux()) throw new PlatformNotSupportedException("This worker requires Linux.");
        var dir = Path.GetDirectoryName(SocketPath) ?? throw new InvalidDataException();
        Directory.CreateDirectory(dir);
        File.Delete(SocketPath);
        using var server = new Socket(AddressFamily.Unix, SocketType.Stream, ProtocolType.Unspecified);
        server.Bind(new UnixDomainSocketEndPoint(SocketPath));
        File.SetUnixFileMode(SocketPath, UnixFileMode.UserRead | UnixFileMode.UserWrite | UnixFileMode.GroupRead | UnixFileMode.GroupWrite);
        server.Listen(16);
        using var stop = new CancellationTokenSource();
        var serving = Accept(server, stop.Token);
        if (args.SequenceEqual(new[] { "--worker-only" })) { await serving; return 0; }
        var launch = new ProcessStartInfo("/app/runtime") { UseShellExecute = false };
        foreach (var arg in args) launch.ArgumentList.Add(arg);
        launch.ArgumentList.Add("--framework-socket"); launch.ArgumentList.Add(SocketPath);
        using var host = Process.Start(launch) ?? throw new InvalidOperationException();
        var exited = host.WaitForExitAsync();
        if (await Task.WhenAny(serving, exited) == serving) { host.Kill(true); await serving; return 1; }
        await stop.CancelAsync();
        return host.ExitCode;
    }
}
