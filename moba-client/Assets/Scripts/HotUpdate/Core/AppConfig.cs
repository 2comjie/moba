using UnityEngine;

namespace Moba.HotUpdate.Core
{
    [CreateAssetMenu(fileName = "AppConfig", menuName = "Moba/AppConfig")]
    public sealed class AppConfig : ScriptableObject
    {
        public string apiBaseUrl = "http://127.0.0.1:8080";
        public string profileName = "default";
    }
}