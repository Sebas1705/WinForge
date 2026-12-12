import {t} from "../../lib/i18n";

/** A folder the step writes into, chosen before the step can run. */
export function DestPicker(p: { label: string; value: string; disabled?: boolean; onPick: () => void }) {
    return (
        <div className="destrow">
            <span className="muted">{p.label}</span>
            <span className="mono grow">{p.value || "—"}</span>
            <button disabled={p.disabled} onClick={p.onPick}>{t("restore.pickDest")}</button>
        </div>
    );
}
