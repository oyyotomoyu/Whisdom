export default {
  title: "設定",
  tabs: {
    users: "ユーザー",
    roles: "ロールと権限",
    system: "システム",
  },
  users: {
    add: "ユーザーを追加",
    form: {
      namePlaceholder: "名前",
      emailPlaceholder: "メールアドレス",
      passwordPlaceholder: "パスワード（8文字以上）",
      submit: "ユーザーを作成",
      submitting: "作成中...",
      cancel: "キャンセル",
      error: "エラーが発生しました。もう一度お試しください。",
      edit: "編集",
      save: "保存",
      newPasswordPlaceholder: "新しいパスワード（変更しない場合は空欄）",
    },
    table: {
      name: "名前",
      email: "メールアドレス",
      role: "ロール",
      status: "状態",
      actions: "操作",
    },
    empty: "ユーザーが見つかりません。",
  },
  roles: {
    add: "ロールを追加",
    permissionsLabel: "権限",
    empty: "ロールが見つかりません。",
  },
  system: {
    modelLabel: "使用中のモデル",
    empty: "利用可能なシステム設定はありません。",
  },
};
