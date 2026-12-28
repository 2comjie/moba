using System;
using TMPro;
using UnityEngine;
using UnityEngine.UI;

namespace Moba.HotUpdate.UI
{
    public sealed class DialogView : UIView
    {
        [SerializeField] private TMP_Text titleText;
        [SerializeField] private TMP_Text messageText;
        [SerializeField] private TMP_Text confirmButtonText;
        [SerializeField] private Button confirmButton;

        private Action _onConfirm;

        public override UILayer Layer => UILayer.Popup;

        protected override void OnCreate()
        {
            confirmButton.onClick.AddListener(HandleConfirmClick);
        }

        public void Show(string title, string message, string confirmLabel = "确定", Action onConfirm = null)
        {
            titleText.text = title;
            messageText.text = message;
            confirmButtonText.text = confirmLabel;
            _onConfirm = onConfirm;
        }

        protected override void OnClose()
        {
            _onConfirm = null;
        }

        private void HandleConfirmClick()
        {
            var cb = _onConfirm;
            InternalClose();
            cb?.Invoke();
        }
    }
}