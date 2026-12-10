import {useState} from "react";
import {api, errText} from "../../api";
import {t} from "../../lib/i18n";
import type {ProfileInfo} from "../../lib/model";
import type {CardId, WidgetsImport} from "../../lib/widgets";

// The desktop widgets a profile carries: nothing is applied before the person confirms.
export function ProfileWidgets({profile, say, onChanged}: {
    profile: ProfileInfo; say: (text: string) => void; onChanged: () => void | Promise<void>;
}) {
    const [preview, setPreview] = useState<WidgetsImport | null>(null);
    const [busy, setBusy] = useState(false);
    if (profile.builtin) return null;

    const cards = Object.entries(profile.widgets?.cards ?? {}).filter(([, card]) => card.on)
        .map(([id]) => t(`widgets.${id as CardId}`));
    const run = async (action: () => Promise<void>) => {
        setBusy(true);
        try {
            await action();
        } catch (e) {
            say(errText(e));
        } finally {
            setBusy(false);
        }
    };
    const store = (include: boolean) => run(async () => {
        if (!await api.WidgetsToProfile(profile.id, include)) {
            say(t("widgets.profileNoneOn"));
            return;
        }
        await onChanged();
        say(t(include ? "widgets.profileSaved" : "widgets.profileRemoved"));
    });

    return (
        <section className="profile-widgets" aria-label={t("widgets.nav")}>
            <p className="muted">{profile.widgets ? t("widgets.profileHas", {cards: cards.join(", ") || "—"}) : t("widgets.profileNone")}</p>
            <div className="actions">
                {profile.widgets && <button disabled={busy} onClick={() => void run(async () => setPreview(await api.WidgetsPreviewProfile(profile.id)))}>{t("widgets.profileApply")}</button>}
                <button className="ghost" disabled={busy} onClick={() => void store(true)}>{t("widgets.profileSave")}</button>
                {profile.widgets && <button className="ghost" disabled={busy} onClick={() => void store(false)}>{t("widgets.profileRemove")}</button>}
            </div>
            {preview && <div role="group" aria-label={t("widgets.importTitle")}>
                <p>{t("widgets.importCards", {cards: preview.cards.map((c) => t(`widgets.${c as CardId}`)).join(", ") || "—"})}</p>
                {(preview.folders?.length ?? 0) > 0 && <p>{t("widgets.importFolders", {items: preview.folders!.join(", ")})}</p>}
                {preview.missing.length > 0 && <p>{t("widgets.importMissing", {items: preview.missing.join(", ")})}</p>}
                <div className="actions">
                    <button className="primary" autoFocus disabled={busy} onClick={() => void run(async () => {
                        await api.WidgetsImport();
                        setPreview(null);
                        say(t("widgets.imported"));
                    })}>{t("widgets.importApply")}</button>
                    <button disabled={busy} onClick={() => setPreview(null)}>{t("common.cancel")}</button>
                </div>
            </div>}
        </section>
    );
}
