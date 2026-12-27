using System;
using System.IO;
using Moba.Net.Crypto;
using Newtonsoft.Json;
using UnityEngine;
namespace Moba.HotUpdate.Core
{
    public sealed class LocalStore
    {
        private sealed class StoredAccount
        {
            [JsonProperty("device_id")] public string DeviceId;
            [JsonProperty("sign_seed")] public string SignSeedBase64;
            [JsonProperty("guest_id")] public string GuestId;
            [JsonProperty("login_token")] public string LoginToken;
            [JsonProperty("login_token_expires_at_sec")] public long LoginTokenExpiresAtSec;
            [JsonProperty("res_version")] public string ResVersion;
        }

        private readonly string _filePath;
        private StoredAccount _data;
        private byte[] _signSeed;
        private string _signPublicKeyBase64Url;

        public LocalStore(string profileName = "default")
        {
            // 按档案名分文件 方便本地双开客户端互测顶号时隔离设备与密钥
            _filePath = Path.Combine(Application.persistentDataPath, $"moba_account_{profileName}.json");
            LoadOrCreate();
        }
        
        public string DeviceId => _data.DeviceId;
        public byte[] SignSeed => _signSeed;
        public string SignPublicKeyBase64Url => _signPublicKeyBase64Url;
        public string GuestId => _data.GuestId ?? string.Empty;
        public string LoginToken => _data.LoginToken ?? string.Empty;
        public long LoginTokenExpiresAtSec => _data.LoginTokenExpiresAtSec;
        public string ResVersion => string.IsNullOrEmpty(_data.ResVersion) ? Application.version : _data.ResVersion;

        public void SaveLogin(string guestId, string loginToken, long expiresAtSec)
        {
            if (!string.IsNullOrEmpty(guestId))
            {
                _data.GuestId = guestId;
            }
            
            if (!string.IsNullOrEmpty(loginToken))
            {
                _data.LoginToken = loginToken;
                _data.LoginTokenExpiresAtSec = expiresAtSec;
            }

            Save();
        }

        public void ClearAccount()
        {
            _data.GuestId = string.Empty;
            _data.LoginToken = string.Empty;
            _data.LoginTokenExpiresAtSec = 0;
            Save();
        }
        
        private void LoadOrCreate()
        {
            var dirty = false;
            if (File.Exists(_filePath))
            {
                try
                {
                    _data = JsonConvert.DeserializeObject<StoredAccount>(File.ReadAllText(_filePath));
                }
                catch (Exception ex)
                {
                    Debug.LogWarning($"[LocalStore] 读取本地账号文件失败将重新初始化 err {ex.Message}");
                }
            }

            if (_data == null)
            {
                _data = new StoredAccount();
                dirty = true;
            }

            if (string.IsNullOrEmpty(_data.DeviceId))
            {
                _data.DeviceId = Guid.NewGuid().ToString("N");
                dirty = true;
            }

            if (!TryDecodeSeed(_data.SignSeedBase64, out _signSeed))
            {
                _signSeed = Ed25519.GenerateSeed();
                _data.SignSeedBase64 = Convert.ToBase64String(_signSeed);
                // 密钥重生成时旧登录凭证绑定已失效 一并清空避免复用失败
                _data.LoginToken = string.Empty;
                _data.LoginTokenExpiresAtSec = 0;
                dirty = true;
            }

            _signPublicKeyBase64Url = Ed25519.ToBase64Url(Ed25519.PublicKeyFromSeed(_signSeed));

            if (dirty)
            {
                Save();
            }
        }
        
        private void Save()
        {
            var dir = Path.GetDirectoryName(_filePath);
            if (!string.IsNullOrEmpty(dir) && !Directory.Exists(dir))
            {
                Directory.CreateDirectory(dir);
            }
            var tmpPath = _filePath + ".tmp";
            File.WriteAllText(tmpPath, JsonConvert.SerializeObject(_data, Formatting.Indented));
            if (File.Exists(_filePath))
            {
                File.Delete(_filePath);
            }
            File.Move(tmpPath, _filePath);
        }
        
        private static bool TryDecodeSeed(string base64, out byte[] seed)
        {
            seed = null;
            if (string.IsNullOrEmpty(base64))
            {
                return false;
            }
            try
            {
                var raw = Convert.FromBase64String(base64);
                if (raw.Length != Ed25519.SeedSize)
                {
                    return false;
                }
                seed = raw;
                return true;
            }
            catch (FormatException)
            {
                return false;
            }
        }
    }
}