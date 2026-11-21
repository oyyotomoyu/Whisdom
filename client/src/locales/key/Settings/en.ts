export default {
  title: "Settings",
  tabs: {
    users: "Users",
    roles: "Roles & permissions",
    system: "System",
  },
  users: {
    add: "Add user",
    table: {
      name: "Name",
      email: "Email",
      role: "Role",
      status: "Status",
      actions: "Actions",
    },
    empty: "No users found.",
  },
  roles: {
    add: "Add role",
    permissionsLabel: "Permissions",
    empty: "No roles found.",
  },
  system: {
    modelLabel: "Active model",
    libraryPathLabel: "Material library path",
    libraryPathHelp: "All uploaded material files are stored here. Only administrators can change this path.",
    save: "Save path",
    saving: "Saving...",
    saved: "Saved",
    empty: "No system settings available.",
  },
};
