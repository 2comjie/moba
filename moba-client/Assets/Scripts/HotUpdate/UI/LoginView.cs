using System;
using TMPro;
using UnityEngine;
using UnityEngine.UI;

namespace Moba.HotUpdate.UI
{
    public sealed class LoginView : UIView
    {
        [SerializeField] private TMP_Text versionText;
        [SerializeField] private TMP_Text statusText;
        [SerializeField] private Button enterButton;

        public event Action OnEnterClick;

        protected override void OnCreate()
        {
            enterButton.onClick.AddListener(() => OnEnterClick?.Invoke());
        }

        public void SetVersionInfo(string text) => versionText.text = text;
        public void SetStatus(string text) => statusText.text = text;
        public void SetInteractable(bool interactable) => enterButton.interactable = interactable;
    }
}