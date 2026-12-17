export default {
  title: "設定",
  tabs: {
    users: "使用者",
    roles: "角色與權限",
    system: "系統",
  },
  users: {
    add: "新增使用者",
    form: {
      namePlaceholder: "姓名",
      emailPlaceholder: "電子郵件",
      passwordPlaceholder: "密碼（至少 8 個字元）",
      submit: "建立使用者",
      submitting: "建立中...",
      cancel: "取消",
      error: "發生錯誤，請再試一次。",
      edit: "編輯",
      save: "儲存",
      newPasswordPlaceholder: "新密碼（留空則不變更）",
    },
    table: {
      name: "姓名",
      email: "電子郵件",
      role: "角色",
      status: "狀態",
      actions: "操作",
    },
    empty: "找不到使用者。",
  },
  roles: {
    add: "新增角色",
    permissionsLabel: "權限",
    empty: "找不到角色。",
  },
  system: {
    modelLabel: "使用中的模型",
    empty: "沒有可用的系統設定。",
  },
};
