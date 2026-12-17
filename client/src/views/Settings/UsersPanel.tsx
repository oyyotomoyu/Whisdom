import { useEffect, useState, type FormEvent } from "react";
import { useTranslation } from "../../../node_modules/react-i18next";
import { createUser, deleteUser, listUsers, updateUser } from "../../requests/users";
import type { UserAccount } from "../../requests/users/types";
import { listRoles } from "../../requests/roles";
import type { Role } from "../../requests/roles/types";
import { Spinner } from "../../components/Spinner";

const emptyForm = { name: "", email: "", password: "", role: "" };

interface EditForm {
  name: string;
  email: string;
  password: string;
  role: string;
  active: boolean;
}

export function UsersPanel() {
  const { t } = useTranslation("settings");
  const [users, setUsers] = useState<UserAccount[]>([]);
  const [roles, setRoles] = useState<Role[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [isFormOpen, setIsFormOpen] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const [form, setForm] = useState(emptyForm);

  const [editingId, setEditingId] = useState<string | null>(null);
  const [editForm, setEditForm] = useState<EditForm | null>(null);
  const [isSavingEdit, setIsSavingEdit] = useState(false);
  const [editError, setEditError] = useState<string | null>(null);

  useEffect(() => {
    Promise.all([listUsers(), listRoles()])
      .then(([loadedUsers, loadedRoles]) => {
        setUsers(loadedUsers);
        setRoles(loadedRoles);
        setForm((prev) => ({ ...prev, role: loadedRoles[0]?.name ?? "" }));
      })
      .finally(() => setIsLoading(false));
  }, []);

  const handleCreate = async (event: FormEvent) => {
    event.preventDefault();
    setFormError(null);
    setIsSubmitting(true);
    try {
      const user = await createUser(form);
      setUsers((prev) => [...prev, user].sort((a, b) => a.name.localeCompare(b.name)));
      setForm({ ...emptyForm, role: roles[0]?.name ?? "" });
      setIsFormOpen(false);
    } catch (err) {
      setFormError(err instanceof Error ? err.message : t("users.form.error"));
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleDelete = async (id: string) => {
    setDeleteError(null);
    try {
      await deleteUser(id);
      setUsers((prev) => prev.filter((u) => u.id !== id));
    } catch (err) {
      setDeleteError(err instanceof Error ? err.message : t("users.form.error"));
    }
  };

  const startEdit = (user: UserAccount) => {
    setEditError(null);
    setEditingId(user.id);
    setEditForm({ name: user.name, email: user.email, password: "", role: user.role, active: user.active });
  };

  const cancelEdit = () => {
    setEditingId(null);
    setEditForm(null);
    setEditError(null);
  };

  const handleSaveEdit = async (event: FormEvent) => {
    event.preventDefault();
    if (!editingId || !editForm) return;

    setEditError(null);
    setIsSavingEdit(true);
    try {
      const updated = await updateUser(editingId, {
        name: editForm.name,
        email: editForm.email,
        role: editForm.role,
        active: editForm.active,
        ...(editForm.password ? { password: editForm.password } : {}),
      });
      setUsers((prev) => prev.map((u) => (u.id === editingId ? updated : u)).sort((a, b) => a.name.localeCompare(b.name)));
      cancelEdit();
    } catch (err) {
      setEditError(err instanceof Error ? err.message : t("users.form.error"));
    } finally {
      setIsSavingEdit(false);
    }
  };

  if (isLoading) return <Spinner />;

  return (
    <div className="users-panel">
      <div className="users-toolbar">
        <button
          type="button"
          className="users-add-button"
          onClick={() => {
            setFormError(null);
            setIsFormOpen((open) => !open);
          }}
        >
          {t("users.add")}
        </button>
      </div>

      {isFormOpen && (
        <form className="users-create-form" onSubmit={handleCreate}>
          <input
            type="text"
            placeholder={t("users.form.namePlaceholder")}
            value={form.name}
            onChange={(event) => setForm({ ...form, name: event.target.value })}
            required
          />
          <input
            type="email"
            placeholder={t("users.form.emailPlaceholder")}
            value={form.email}
            onChange={(event) => setForm({ ...form, email: event.target.value })}
            required
          />
          <input
            type="password"
            placeholder={t("users.form.passwordPlaceholder")}
            value={form.password}
            onChange={(event) => setForm({ ...form, password: event.target.value })}
            minLength={8}
            required
          />
          <select
            value={form.role}
            onChange={(event) => setForm({ ...form, role: event.target.value })}
            required
          >
            {roles.map((role) => (
              <option key={role.id} value={role.name}>
                {role.name}
              </option>
            ))}
          </select>

          {formError && <p className="users-form-error">{formError}</p>}

          <div className="users-form-actions">
            <button type="submit" disabled={isSubmitting}>
              {isSubmitting ? t("users.form.submitting") : t("users.form.submit")}
            </button>
            <button type="button" className="link-button" onClick={() => setIsFormOpen(false)}>
              {t("users.form.cancel")}
            </button>
          </div>
        </form>
      )}

      {deleteError && <p className="users-form-error">{deleteError}</p>}

      {users.length === 0 ? (
        <p className="settings-empty">{t("users.empty")}</p>
      ) : (
        <table className="settings-table">
          <thead>
            <tr>
              <th>{t("users.table.name")}</th>
              <th>{t("users.table.email")}</th>
              <th>{t("users.table.role")}</th>
              <th>{t("users.table.status")}</th>
              <th>{t("users.table.actions")}</th>
            </tr>
          </thead>
          <tbody>
            {users.map((user) =>
              editingId === user.id && editForm ? (
                <tr key={user.id} className="users-edit-row">
                  <td colSpan={5}>
                    <form className="users-edit-form" onSubmit={handleSaveEdit}>
                      <input
                        type="text"
                        placeholder={t("users.form.namePlaceholder")}
                        value={editForm.name}
                        onChange={(event) => setEditForm({ ...editForm, name: event.target.value })}
                        required
                      />
                      <input
                        type="email"
                        placeholder={t("users.form.emailPlaceholder")}
                        value={editForm.email}
                        onChange={(event) => setEditForm({ ...editForm, email: event.target.value })}
                        required
                      />
                      <input
                        type="password"
                        placeholder={t("users.form.newPasswordPlaceholder")}
                        value={editForm.password}
                        onChange={(event) => setEditForm({ ...editForm, password: event.target.value })}
                        minLength={8}
                      />
                      <select
                        value={editForm.role}
                        onChange={(event) => setEditForm({ ...editForm, role: event.target.value })}
                        required
                      >
                        {roles.map((role) => (
                          <option key={role.id} value={role.name}>
                            {role.name}
                          </option>
                        ))}
                      </select>
                      <select
                        value={editForm.active ? "active" : "disabled"}
                        onChange={(event) => setEditForm({ ...editForm, active: event.target.value === "active" })}
                      >
                        <option value="active">Active</option>
                        <option value="disabled">Disabled</option>
                      </select>

                      {editError && <p className="users-form-error">{editError}</p>}

                      <div className="users-form-actions">
                        <button type="submit" disabled={isSavingEdit}>
                          {isSavingEdit ? t("users.form.submitting") : t("users.form.save")}
                        </button>
                        <button type="button" className="link-button" onClick={cancelEdit}>
                          {t("users.form.cancel")}
                        </button>
                      </div>
                    </form>
                  </td>
                </tr>
              ) : (
                <tr key={user.id}>
                  <td>{user.name}</td>
                  <td>{user.email}</td>
                  <td>{user.role}</td>
                  <td>{user.active ? "Active" : "Disabled"}</td>
                  <td>
                    <button type="button" className="link-button" onClick={() => startEdit(user)}>
                      {t("users.form.edit")}
                    </button>{" "}
                    <button type="button" className="link-button" onClick={() => handleDelete(user.id)}>
                      Delete
                    </button>
                  </td>
                </tr>
              )
            )}
          </tbody>
        </table>
      )}
    </div>
  );
}
