using System;
using System.Threading;
using Cysharp.Threading.Tasks;
using Moba.HotUpdate.Core;
using Moba.HotUpdate.Net;
using Moba.HotUpdate.UI;
using Moba.Pb.Client;
using UnityEngine;

namespace Moba.HotUpdate.Flow
{
    public sealed class LoginPresenter : IDisposable
    {
        private const string LoginViewPath = "UI/LoginView";
        private const string DialogViewPath = "UI/DialogView";
        private const int ErrMaintenanceCode = 1009;

        private readonly LocalStore _store;
        private readonly ApiClient _api;
        private readonly GateClient _gate;
        private readonly UIManager _ui;
        private readonly CancellationTokenSource _cts;

        private LoginView _view;
        private bool _busy;

        public LoginPresenter(LocalStore store, ApiClient api, GateClient gate, UIManager ui, CancellationToken appCt)
        {
            _store = store;
            _api = api;
            _gate = gate;
            _ui = ui;
            _cts = CancellationTokenSource.CreateLinkedTokenSource(appCt);

            _gate.OnPong += HandlePong;
            _gate.OnKicked += HandleKicked;
            _gate.OnDisconnected += HandleDisconnected;
        }

        public async UniTask StartAsync()
        {
            _view = await _ui.OpenAsync<LoginView>(LoginViewPath, _cts.Token);
            _view.OnEnterClick += () => EnterGameAsync().Forget();

            await CheckVersionAsync();
        }

        private async UniTask CheckVersionAsync()
        {
            _view.SetInteractable(false);
            _view.SetStatus("正在检查版本...");

            try
            {
                var ver = await _api.GetVersionAsync(_cts.Token);
                if (!string.IsNullOrEmpty(ver.NewApiAddress))
                {
                    _api.SetBaseUrl(ver.NewApiAddress);
                    ver = await _api.GetVersionAsync(_cts.Token);
                }

                _view.SetVersionInfo($"v{Application.version} (Res {_store.ResVersion})");

                if (ver.Maintain)
                {
                    _view.SetStatus("服务器维护中");
                    await ShowDialogAsync("停服维护", ver.MaintainMsg, "重试", () => CheckVersionAsync().Forget());
                    return;
                }

                if (ver.CodeForceUpdate)
                {
                    _view.SetStatus($"发现新版本 v{ver.LatestCodeVersion}");
                    await ShowDialogAsync("需要更新", $"请升级客户端至 v{ver.LatestCodeVersion}", "重新检查", () => CheckVersionAsync().Forget());
                    return;
                }

                _view.SetStatus("点击进入游戏");
                _view.SetInteractable(true);
            }
            catch (OperationCanceledException)
            {
            }
            catch (Exception ex)
            {
                _view.SetStatus($"版本检查失败: {ex.Message}");
                await ShowDialogAsync("连接失败", ex.Message, "重试", () => CheckVersionAsync().Forget());
            }
        }

        private async UniTaskVoid EnterGameAsync()
        {
            if (_busy) return;
            _busy = true;
            _view.SetInteractable(false);

            try
            {
                _view.SetStatus("正在登录...");
                var loginRsp = await _api.LoginAutoAsync(_cts.Token);

                _view.SetStatus("正在连接网关...");
                var recRsp = await _api.GetReconnectInfoAsync(_cts.Token);
                var gateInfo = recRsp.GateInfo;

                await _gate.ConnectAndBindAsync(gateInfo.Host, gateInfo.Port, gateInfo.Ticket, _cts.Token);
                _view.SetStatus($"已连接 Gate ({gateInfo.Host}:{gateInfo.Port}) | UID {loginRsp.Uid} | 状态 {recRsp.State}");
            }
            catch (OperationCanceledException)
            {
            }
            catch (ApiException ex) when (ex.Code == ErrMaintenanceCode)
            {
                _view.SetStatus($"维护中: {ex.ServerMsg}");
                await ShowDialogAsync("停服维护", ex.ServerMsg);
            }
            catch (Exception ex)
            {
                _view.SetStatus($"进入游戏失败: {ex.Message}");
                await ShowDialogAsync("提示", ex.Message);
            }
            finally
            {
                _busy = false;
                if (_view != null)
                {
                    _view.SetInteractable(true);
                }
            }
        }

        private void HandlePong(long rttMs)
        {
            if (_view != null && _gate.IsConnected)
            {
                _view.SetStatus($"Gate 在线 ({_gate.ConnectedEndpoint}) | UID {_api.Uid} | RTT {rttMs}ms");
            }
        }

        private void HandleKicked(KickReason reason, string msg)
        {
            var title = reason == KickReason.DuplicateLogin ? "异地登录" : "服务器通知";
            _view?.SetStatus($"已下线: {msg}");
            ShowDialogAsync(title, msg).Forget();
        }

        private void HandleDisconnected(string reason)
        {
            _view?.SetStatus($"连接已断开 ({reason})，请重新进入");
        }

        private async UniTask ShowDialogAsync(string title, string message, string confirmLabel = "确定", Action onConfirm = null)
        {
            var dialog = await _ui.OpenAsync<DialogView>(DialogViewPath, _cts.Token);
            dialog.Show(title, message, confirmLabel, onConfirm);
        }

        public void Dispose()
        {
            _gate.OnPong -= HandlePong;
            _gate.OnKicked -= HandleKicked;
            _gate.OnDisconnected -= HandleDisconnected;
            _cts.Cancel();
            _cts.Dispose();
        }
    }
}