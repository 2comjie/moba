using System;
using Newtonsoft.Json;

namespace Moba.HotUpdate.Net
{
    public sealed class ApiException : Exception
    {
        public ApiException(int code, string msg) : base($"[{code}] {msg}")
        {
            Code = code;
            ServerMsg = msg ?? string.Empty;
        }

        public int Code { get; }
        public string ServerMsg { get; }
    }

    public sealed class ApiReply<T>
    {
        [JsonProperty("code")] public int Code;
        [JsonProperty("data")] public T Data;
        [JsonProperty("msg")] public string Msg;
    }

    public sealed class GetVersionRsp
    {
        [JsonProperty("code_force_update")] public bool CodeForceUpdate;
        [JsonProperty("in_debug_white_list")] public bool InDebugWhiteList;
        [JsonProperty("latest_code_version")] public string LatestCodeVersion;
        [JsonProperty("latest_res_address")] public string LatestResAddress;
        [JsonProperty("latest_res_version")] public string LatestResVersion;
        [JsonProperty("maintain")] public bool Maintain;
        [JsonProperty("maintain_msg")] public string MaintainMsg;
        [JsonProperty("new_api_address")] public string NewApiAddress;
        [JsonProperty("server_time_sec")] public long ServerTimeSec;
        [JsonProperty("server_time_zone")] public string ServerTimeZone;

        [JsonProperty("server_utc_offset_min")]
        public int ServerUtcOffsetMin;
    }

    public static class LoginType
    {
        public const int Guest = 1;
        public const int HttpToken = 2;
        public const int Debug = 3;
    }

    public sealed class LoginReq
    {
        [JsonProperty("debug_login", NullValueHandling = NullValueHandling.Ignore)]
        public DebugLogin DebugLogin;

        [JsonProperty("guest_login", NullValueHandling = NullValueHandling.Ignore)]
        public GuestLogin GuestLogin;

        [JsonProperty("http_token_login", NullValueHandling = NullValueHandling.Ignore)]
        public HttpTokenLogin HttpTokenLogin;

        [JsonProperty("login_type")] public int LoginType;
        [JsonProperty("sign_public_key")] public string SignPublicKey;
    }

    public sealed class GuestLogin
    {
        [JsonProperty("guest_id")] public string GuestId;
    }

    public sealed class HttpTokenLogin
    {
        [JsonProperty("token")] public string Token;
    }

    public sealed class DebugLogin
    {
        [JsonProperty("uid")] public string Uid;
    }

    public sealed class LoginRsp
    {
        [JsonProperty("access_expires_at_sec")]
        public long AccessExpiresAtSec;

        [JsonProperty("access_token")] public string AccessToken;
        [JsonProperty("expires_at_sec")] public long ExpiresAtSec;
        [JsonProperty("is_register")] public bool IsRegister;
        [JsonProperty("login_type")] public int LoginType;
        [JsonProperty("open_id")] public string OpenId;
        [JsonProperty("server_time_sec")] public long ServerTimeSec;
        [JsonProperty("token")] public string Token;
        [JsonProperty("uid")] public ulong Uid;
    }

    public enum ReconnectState
    {
        Idle = 0,
        Team = 1,
        Matching = 2,
        Battle = 3
    }

    public sealed class GetReconnectInfoRsp
    {
        [JsonProperty("gate_info")] public GateInfo GateInfo;
        [JsonProperty("server_time_sec")] public long ServerTimeSec;
        [JsonProperty("state")] public ReconnectState State;
    }

    public sealed class GateInfo
    {
        [JsonProperty("host")] public string Host;
        [JsonProperty("port")] public int Port;
        [JsonProperty("ticket")] public string Ticket;
    }
}