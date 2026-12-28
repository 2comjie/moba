using Cysharp.Threading.Tasks;
using Moba.HotUpdate.Flow;
using Moba.HotUpdate.Net;
using Moba.HotUpdate.UI;
using UnityEngine;

namespace Moba.HotUpdate.Core
{
    public sealed class AppBoot : MonoBehaviour
    {
        [SerializeField] private AppConfig config;
        [SerializeField] private Transform uiRoot;

        private UIManager _ui;
        private GateClient _gate;
        private LoginPresenter _login;

        private void Awake()
        {
            DontDestroyOnLoad(gameObject);
        }

        private void Start()
        {
            BootAsync().Forget();
        }

        private async UniTaskVoid BootAsync()
        {
            var cfg = config != null ? config : Resources.Load<AppConfig>("AppConfig");
            var store = new LocalStore(cfg.profileName);
            var api = new ApiClient(cfg.apiBaseUrl, store);
            var assets = new ResourceAssetLoader();

            _gate = new GateClient();
            _ui = new UIManager(uiRoot, assets);
            _login = new LoginPresenter(store, api, _gate, _ui, destroyCancellationToken);

            await _login.StartAsync();
        }

        private void OnDestroy()
        {
            _login?.Dispose();
            _gate?.Dispose();
            _ui?.Dispose();
        }
    }
}