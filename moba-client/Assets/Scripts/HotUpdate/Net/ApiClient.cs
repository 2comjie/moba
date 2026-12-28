using System;
using System.Diagnostics;
using System.Security.Cryptography;
using System.Text;
using System.Threading;
using Cysharp.Threading.Tasks;
using Moba.HotUpdate.Core;
using Moba.HotUpdate.Net.Crypto;
using Newtonsoft.Json;
using UnityEngine;
using UnityEngine.Networking;
using Debug = UnityEngine.Debug;

namespace Moba.HotUpdate.Net
{
    public sealed class ApiClient
    {
        private const int TimeoutSec = 10;
        private const int ErrUnauthorizedCode = 1002;
        private readonly string _appVersion;
        private readonly string _deviceOs;
        private readonly string _platform;

        private readonly LocalStore _store;

        private long _serverTimeOffsetSec;

        public ApiClient(string baseUrl, LocalStore store)
        {
            BaseUrl = baseUrl.TrimEnd('/');
            _store = store;
            _platform = ResolvePlatform();
            _appVersion = Application.version;
            _deviceOs = SystemInfo.operatingSystem;
        }

        public ulong Uid { get; private set; }
        public string AccessToken { get; private set; }
        public long AccessExpiresAtSec { get; private set; }
        public string BaseUrl { get; private set; }

        public void SetBaseUrl(string newBaseUrl)
        {
            if (!string.IsNullOrEmpty(newBaseUrl)) BaseUrl = newBaseUrl.TrimEnd('/');
        }

        public UniTask<GetVersionRsp> GetVersionAsync(CancellationToken ct = default)
        {
            return SendPostAsync<GetVersionRsp>("/open/version", null, false, ct);
        }

        public async UniTask<LoginRsp> LoginGuestAsync(string guestId, CancellationToken ct = default)
        {
            var req = new LoginReq
            {
                LoginType = LoginType.Guest,
                SignPublicKey = _store.SignPublicKeyBase64Url,
                GuestLogin = new GuestLogin { GuestId = guestId ?? string.Empty }
            };
            var rsp = await SendPostAsync<LoginRsp>("/open/account/login", req, false, ct);
            ApplyLoginSession(rsp, true);
            return rsp;
        }

        public async UniTask<LoginRsp> LoginHttpTokenAsync(string loginToken, CancellationToken ct = default)
        {
            var req = new LoginReq
            {
                LoginType = LoginType.HttpToken,
                SignPublicKey = _store.SignPublicKeyBase64Url,
                HttpTokenLogin = new HttpTokenLogin { Token = loginToken }
            };
            var rsp = await SendPostAsync<LoginRsp>("/open/account/login", req, false, ct);
            ApplyLoginSession(rsp, true);
            return rsp;
        }

        public async UniTask<LoginRsp> LoginDebugAsync(string uid, CancellationToken ct = default)
        {
            var req = new LoginReq
            {
                LoginType = LoginType.Debug,
                SignPublicKey = _store.SignPublicKeyBase64Url,
                DebugLogin = new DebugLogin { Uid = uid }
            };
            var rsp = await SendPostAsync<LoginRsp>("/open/account/login", req, false, ct);
            ApplyLoginSession(rsp, false);
            return rsp;
        }

        // 自动登录优先复用本地 HttpToken 续期 失效时回退游客登录 本地清库导致旧 guest_id 失效时自动重注册
        public async UniTask<LoginRsp> LoginAutoAsync(CancellationToken ct = default)
        {
            var nowSec = NowServerUnixSec();
            if (!string.IsNullOrEmpty(_store.LoginToken) && _store.LoginTokenExpiresAtSec - nowSec > 30)
                try
                {
                    return await LoginHttpTokenAsync(_store.LoginToken, ct);
                }
                catch (ApiException ex) when (ex.Code == ErrUnauthorizedCode)
                {
                    Debug.LogWarning($"[ApiClient] HttpToken 续期失效回退游客登录 err {ex.Message}");
                }

            if (!string.IsNullOrEmpty(_store.GuestId))
                try
                {
                    return await LoginGuestAsync(_store.GuestId, ct);
                }
                catch (ApiException)
                {
                    _store.ClearAccount();
                }

            return await LoginGuestAsync(string.Empty, ct);
        }

        public UniTask<GetReconnectInfoRsp> GetReconnectInfoAsync(CancellationToken ct = default)
        {
            return SendPostAsync<GetReconnectInfoRsp>("/client/reconnect/info", null, true, ct);
        }

        private void ApplyLoginSession(LoginRsp rsp, bool persist)
        {
            Uid = rsp.Uid;
            AccessToken = rsp.AccessToken;
            AccessExpiresAtSec = rsp.AccessExpiresAtSec;
            if (rsp.ServerTimeSec > 0)
                _serverTimeOffsetSec = rsp.ServerTimeSec - DateTimeOffset.UtcNow.ToUnixTimeSeconds();
            if (persist) _store.SaveLogin(rsp.OpenId, rsp.Token, rsp.ExpiresAtSec);
        }

        private async UniTask<TRsp> SendPostAsync<TRsp>(string path, object bodyObj, bool requireAuth,
            CancellationToken ct)
        {
            var bodyJson = bodyObj == null ? "{}" : JsonConvert.SerializeObject(bodyObj);
            var bodyBytes = Encoding.UTF8.GetBytes(bodyJson);
            var resVersion = _store.ResVersion;
            var url = BaseUrl + path;

            using var request = new UnityWebRequest(url, UnityWebRequest.kHttpVerbPOST);
            request.uploadHandler = new UploadHandlerRaw(bodyBytes);
            request.downloadHandler = new DownloadHandlerBuffer();
            request.timeout = TimeoutSec;

            request.SetRequestHeader("Content-Type", "application/json");
            request.SetRequestHeader("X-Platform", _platform);
            request.SetRequestHeader("X-Device-Id", _store.DeviceId);
            request.SetRequestHeader("X-App-Version", _appVersion);
            request.SetRequestHeader("X-Res-Version", resVersion);
            request.SetRequestHeader("X-Device-Os", _deviceOs);

            if (requireAuth)
            {
                if (string.IsNullOrEmpty(AccessToken)) throw new ApiException(ErrUnauthorizedCode, "尚未登录");
                var ts = NowServerUnixSec();
                var escapedPath = new Uri(url).AbsolutePath;
                var sign = SignPop("POST", escapedPath, ts, resVersion, AccessToken, bodyBytes);
                request.SetRequestHeader("Authorization", "PoP " + AccessToken);
                request.SetRequestHeader("X-Timestamp", ts.ToString());
                request.SetRequestHeader("X-Sign", sign);
            }

            var sw = Stopwatch.StartNew();
            try
            {
                await request.SendWebRequest().ToUniTask(cancellationToken: ct);
            }
            catch (UnityWebRequestException ex)
            {
                Debug.LogError(
                    $"[ApiClient] POST {path} failed status {request.responseCode} cost_ms {sw.ElapsedMilliseconds} err {ex.Message}");
                throw new Exception($"HTTP 请求失败 path {path} err {ex.Message}", ex);
            }

            SyncServerTime(request);

            var traceId = request.GetResponseHeader("X-Trace-Id") ?? string.Empty;
            var rawResponse = request.downloadHandler.text;
            var reply = JsonConvert.DeserializeObject<ApiReply<TRsp>>(rawResponse);
            if (reply == null)
            {
                Debug.LogError(
                    $"[ApiClient] POST {path} empty_reply cost_ms {sw.ElapsedMilliseconds} trace_id {traceId}");
                throw new Exception($"服务端返回空响应 path {path}");
            }

            if (reply.Code != 0)
            {
                Debug.LogWarning(
                    $"[ApiClient] POST {path} biz_err code {reply.Code} msg {reply.Msg} cost_ms {sw.ElapsedMilliseconds} trace_id {traceId}");
                throw new ApiException(reply.Code, reply.Msg);
            }

#if UNITY_EDITOR || DEVELOPMENT_BUILD
            Debug.Log(
                $"[ApiClient] POST {path} ok cost_ms {sw.ElapsedMilliseconds} trace_id {traceId} body {rawResponse}");
#else
            Debug.Log($"[ApiClient] POST {path} ok cost_ms {sw.ElapsedMilliseconds} trace_id {traceId}");
#endif
            return reply.Data;
        }

        private string SignPop(string method, string escapedPath, long ts, string resVersion, string accessToken,
            byte[] bodyBytes)
        {
            var tkSum = Sha256LowerHex(Encoding.UTF8.GetBytes(accessToken));
            var bodySum = Sha256LowerHex(bodyBytes);
            var payload = string.Join("\n",
                method,
                escapedPath,
                ts.ToString(),
                _platform,
                _store.DeviceId,
                _appVersion,
                resVersion,
                _deviceOs,
                tkSum,
                bodySum);
            var sig = Ed25519.Sign(_store.SignSeed, Encoding.UTF8.GetBytes(payload));
            return Ed25519.ToBase64Url(sig);
        }

        private void SyncServerTime(UnityWebRequest request)
        {
            var header = request.GetResponseHeader("X-Server-Time");
            if (long.TryParse(header, out var serverSec) && serverSec > 0)
                _serverTimeOffsetSec = serverSec - DateTimeOffset.UtcNow.ToUnixTimeSeconds();
        }

        private long NowServerUnixSec()
        {
            return DateTimeOffset.UtcNow.ToUnixTimeSeconds() + _serverTimeOffsetSec;
        }

        private static string Sha256LowerHex(byte[] data)
        {
            using var sha = SHA256.Create();
            var hash = sha.ComputeHash(data);
            var sb = new StringBuilder(hash.Length * 2);
            foreach (var b in hash) sb.Append(b.ToString("x2"));
            return sb.ToString();
        }

        private static string ResolvePlatform()
        {
            return Application.platform switch
            {
                RuntimePlatform.IPhonePlayer => "iOS",
                RuntimePlatform.Android => "Android",
                RuntimePlatform.OSXEditor or RuntimePlatform.OSXPlayer => "macOS",
                RuntimePlatform.WindowsEditor or RuntimePlatform.WindowsPlayer => "Windows",
                _ => Application.platform.ToString()
            };
        }
    }
}