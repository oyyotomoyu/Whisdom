import { useTranslation } from "../../../node_modules/react-i18next";
import type { Material } from "../../requests/materials/types";
import "./MaterialsTable.css";

interface MaterialsTableProps {
  materials: Material[];
  onDelete: (id: string) => void;
  onReprocess: (id: string) => void;
}

export function MaterialsTable({ materials, onDelete, onReprocess }: MaterialsTableProps) {
  const { t } = useTranslation("materials");

  if (materials.length === 0) {
    return <p className="materials-table-empty">{t("table.empty")}</p>;
  }

  return (
    <div className="materials-table-wrap">
      <table className="materials-table">
        <thead>
          <tr>
            <th>{t("table.name")}</th>
            <th>{t("table.type")}</th>
            <th>{t("table.sourceType")}</th>
            <th>{t("table.sourceLocation")}</th>
            <th>{t("table.uploadedAt")}</th>
            <th>{t("table.uploadedBy")}</th>
            <th>{t("table.status")}</th>
            <th>{t("table.destination")}</th>
            <th>{t("table.rag")}</th>
            <th>{t("table.training")}</th>
            <th>{t("table.actions")}</th>
          </tr>
        </thead>
        <tbody>
          {materials.map((material) => (
            <tr key={material.id}>
              <td>{material.filename}</td>
              <td>{material.type}</td>
              <td>{material.sourceType ? t(`upload.sourceTypes.${material.sourceType}`) : t("table.sourceUpload")}</td>
              <td className="materials-source-location">{material.sourceLocation ?? material.filename}</td>
              <td>{new Date(material.uploadedAt).toLocaleString()}</td>
              <td>{material.uploadedBy}</td>
              <td>
                <span className={`status-pill status-${material.status}`}>{t(`status.${material.status}`)}</span>
              </td>
              <td>{material.destinationPath}</td>
              <td>{material.ragAvailable ? "✓" : "—"}</td>
              <td>{material.trainingAvailable ? "✓" : "—"}</td>
              <td>
                <div className="materials-row-actions">
                  <button type="button" onClick={() => onReprocess(material.id)}>
                    {t("actions.reprocess")}
                  </button>
                  <button
                    type="button"
                    className="danger"
                    onClick={() => {
                      if (window.confirm(t("deleteConfirm"))) onDelete(material.id);
                    }}
                  >
                    {t("actions.delete")}
                  </button>
                </div>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
