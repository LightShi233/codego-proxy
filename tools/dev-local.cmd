@echo off
REM Start the fake OpenCode Go gateway and the proxy, both pointed at each
REM other, so Qoder can exercise the header chain without touching a real key.
REM
REM   tools\dev-local.cmd
REM
REM Qoder provider config:
REM   Base URL  http://127.0.0.1:32127/v1
REM   API Key   any non-empty value
REM   Model     hy3  or  deepseek-v4.1-flash
setlocal

set QGP_PORT=32127
set QGP_UPSTREAM_BASE=http://127.0.0.1:32128/inference/go
set OPENCODE_API_KEY=oc_sk_dev_fake

echo [1/2] starting fake gateway on 32128 ...
start "fake-go" cmd /c "cd /d %~dp0.. && python tools\fake_go_endpoint.py --port 32128"

timeout /t 2 /nobreak >nul

echo [2/2] starting proxy on 32127 -> 32128 ...
start "qoder-shim-opencode-go" cmd /c "cd /d %~dp0.. && go run .\cmd\qoder-shim-opencode-go"

echo.
echo   Qoder Base URL : http://127.0.0.1:32127/v1
echo   Qoder API Key  : oc_sk_dev_fake   (or anything non-empty)
echo   Models         : hy3 , deepseek-v4.1-flash
echo.
echo Watch fake_go_endpoint.log for each request's verdict and headers.
echo Close both spawned windows to stop.
endlocal
