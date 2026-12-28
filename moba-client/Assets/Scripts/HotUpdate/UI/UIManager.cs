using System;
using System.Collections.Generic;
using System.Threading;
using Cysharp.Threading.Tasks;
using Moba.HotUpdate.Core;
using UnityEngine;
using UnityEngine.UI;
using Object = UnityEngine.Object;

namespace Moba.HotUpdate.UI
{
    public sealed class UIManager : IDisposable
    {
        private readonly IAssetLoader _assets;
        private readonly Dictionary<UILayer, RectTransform> _layers = new();
        private readonly Dictionary<Type, UIView> _views = new();

        public UIManager(Transform uiRoot, IAssetLoader assets)
        {
            _assets = assets;
            foreach (UILayer layer in Enum.GetValues(typeof(UILayer))) _layers[layer] = CreateLayerNode(uiRoot, layer);
        }

        public void Dispose()
        {
            foreach (var view in _views.Values)
                if (view != null)
                {
                    view.InternalClose();
                    Object.Destroy(view.gameObject);
                }

            _views.Clear();
        }

        public async UniTask<T> OpenAsync<T>(string assetPath, CancellationToken ct = default) where T : UIView
        {
            var type = typeof(T);
            if (_views.TryGetValue(type, out var existing))
            {
                existing.transform.SetAsLastSibling();
                existing.InternalOpen();
                return (T)existing;
            }

            var prefab = await _assets.LoadAsync<GameObject>(assetPath, ct);
            var instance = Object.Instantiate(prefab);
            var view = instance.GetComponent<T>();
            if (view == null)
            {
                Object.Destroy(instance);
                throw new Exception($"UI Prefab 缺少组件 path {assetPath} type {type.Name}");
            }

            var parent = _layers[view.Layer];
            var rect = (RectTransform)view.transform;
            rect.SetParent(parent, false);
            StretchFull(rect);

            view.InternalCreate();
            _views[type] = view;
            view.InternalOpen();
            return view;
        }

        public void Close<T>() where T : UIView
        {
            if (_views.TryGetValue(typeof(T), out var view) && view != null) view.InternalClose();
        }

        private static RectTransform CreateLayerNode(Transform parent, UILayer layer)
        {
            var go = new GameObject(layer.ToString(), typeof(RectTransform), typeof(Canvas), typeof(GraphicRaycaster));
            var rect = (RectTransform)go.transform;
            rect.SetParent(parent, false);
            StretchFull(rect);

            // 必须挂到根 Canvas 且激活后再开 overrideSorting 否则排序值不生效
            var canvas = go.GetComponent<Canvas>();
            canvas.overrideSorting = true;
            canvas.sortingOrder = (int)layer * 100;
            return rect;
        }

        private static void StretchFull(RectTransform rect)
        {
            rect.anchorMin = Vector2.zero;
            rect.anchorMax = Vector2.one;
            rect.offsetMin = Vector2.zero;
            rect.offsetMax = Vector2.zero;
            rect.localScale = Vector3.one;
        }
    }
}