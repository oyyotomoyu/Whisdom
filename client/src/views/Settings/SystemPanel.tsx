import { useEffect, useState } from "react";
import { useTranslation } from "../../../node_modules/react-i18next";
import { getSystemConfig, listModels, updateSystemConfig } from "../../requests/system";
import type { ModelInfo } from "../../requests/system/types";
import { Spinner } from "../../components/Spinner";

export function SystemPanel() {
  const { t } = useTranslation("settings");
  const [models, setModels] = useState<ModelInfo[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [libraryPath, setLibraryPath] = useState("");
  const [isSaving, setIsSaving] = useState(false);
  const [saved, setSaved] = useState(false);

  useEffect(() => {
    Promise.all([listModels(), getSystemConfig()])
      .then(([nextModels, config]) => {
        setModels(nextModels);
        setLibraryPath(config.training_material_path);
      })
      .finally(() => setIsLoading(false));
  }, []);

  if (isLoading) return <Spinner />;
  return (
    <div className="system-settings">
      <form
        className="system-setting-card"
        onSubmit={async (event) => {
          event.preventDefault();
          setIsSaving(true);
          setSaved(false);
          try {
            const config = await updateSystemConfig(libraryPath);
            setLibraryPath(config.training_material_path);
            setSaved(true);
          } finally {
            setIsSaving(false);
          }
        }}
      >
        <label htmlFor="materialLibraryPath">{t("system.libraryPathLabel")}</label>
        <p>{t("system.libraryPathHelp")}</p>
        <input id="materialLibraryPath" value={libraryPath} onChange={(event) => setLibraryPath(event.target.value)} required />
        <button type="submit" disabled={isSaving}>{isSaving ? t("system.saving") : t("system.save")}</button>
        {saved && <span className="settings-saved">{t("system.saved")}</span>}
      </form>
      <h2>{t("system.modelLabel")}</h2>
      {models.length === 0 ? <p className="settings-empty">{t("system.empty")}</p> : (
        <ul className="roles-list">
          {models.map((model) => (
            <li key={model.id} className="role-card">
              <span className="role-name">{model.name}</span>
              {model.active && <span className="active-badge">Active</span>}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
