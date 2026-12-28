using UnityEngine;

namespace Moba.HotUpdate.UI
{
    public enum UILayer
    {
        Bottom = 0, // 底层常驻（如大厅主背景）
        Normal = 1, // 常规全屏页（如登录页、排位、商城）
        Popup = 2, // 弹窗（如维护提示、顶号提示、确认框）
        Top = 3 // 顶层遮罩（如全局 Loading、飘字 Toast）
    }

    public abstract class UIView : MonoBehaviour
    {
        public virtual UILayer Layer => UILayer.Normal;

        internal void InternalCreate()
        {
            OnCreate();
        }

        internal void InternalOpen()
        {
            gameObject.SetActive(true);
            OnOpen();
        }

        internal void InternalClose()
        {
            OnClose();
            gameObject.SetActive(false);
        }

        protected virtual void OnCreate()
        {
        }

        protected virtual void OnOpen()
        {
        }

        protected virtual void OnClose()
        {
        }
    }
}