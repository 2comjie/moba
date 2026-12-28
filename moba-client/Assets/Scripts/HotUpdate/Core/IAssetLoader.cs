using System;
using System.Threading;
using Cysharp.Threading.Tasks;
using UnityEngine;
using Object = UnityEngine.Object;

namespace Moba.HotUpdate.Core
{
    public interface IAssetLoader
    {
        UniTask<T> LoadAsync<T>(string path, CancellationToken ct = default) where T : Object;
        void Release(Object asset);
    }

    public sealed class ResourceAssetLoader : IAssetLoader
    {
        public async UniTask<T> LoadAsync<T>(string path, CancellationToken ct = default) where T : Object
        {
            var req = Resources.LoadAsync<T>(path);
            await req.ToUniTask(cancellationToken: ct);
            var asset = req.asset as T;
            if (asset == null) throw new Exception($"资源加载失败 path {path} type {typeof(T).Name}");
            return asset;
        }

        public void Release(Object asset)
        {
            // Resources 模式下无需逐个卸载 Prefab 后续切 YooAsset 时在此释放 AssetHandle
        }
    }
}