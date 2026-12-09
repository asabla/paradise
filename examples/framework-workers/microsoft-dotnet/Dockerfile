FROM mcr.microsoft.com/dotnet/sdk:11.0.101@sha256:6a14ece77c00a311b43289dd63ba7ae5aec70242374648fb9c32e629a1434f7d AS build
WORKDIR /src
COPY microsoft-dotnet/Worker.csproj microsoft-dotnet/packages.lock.json ./
RUN dotnet restore --locked-mode
COPY microsoft-dotnet/*.cs ./
RUN dotnet publish --no-restore -c Release -o /out
FROM mcr.microsoft.com/dotnet/runtime:11.0.1@sha256:2aab48e9619381d996363a9cdfc23d7f3b3c33a4d86f79e8c5c5b9be716ed7ab
ENV DOTNET_CLI_TELEMETRY_OPTOUT=1 DOTNET_EnableDiagnostics=0
WORKDIR /app
COPY --from=build /out/ /app/
COPY --chmod=0555 paradise-runtime /app/runtime
USER 10001:10001
ENTRYPOINT ["dotnet", "/app/Worker.dll"]
