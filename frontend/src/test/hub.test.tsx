import {readFileSync} from "node:fs";
import {resolve} from "node:path";
import {render, screen, waitFor, within} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {beforeEach, expect, it, vi} from "vitest";
import type {HubView} from "../lib/hub";
import {DEFAULTS, save} from "../lib/settings";
import Launcher from "../views/hub/Launcher";
import {api, emit, resetApi} from "./apiMock";

vi.mock("../api", async () => (await import("./apiMock")).moduleMock);

const view: HubView = {
    groups: Array.from({length: 10}, (_, index) => ({
        name: index === 0 ? "" : `Group ${index + 1}`,
        apps: [{id: `app-${index}`, name: index === 0 ? "Éditeur" : `App ${index + 1}`, catalogId: ""}],
    })),
    uncatalogued: [{id: "zip", name: "7-Zip", catalogId: ""}],
};

beforeEach(() => {
    resetApi();
    save({...DEFAULTS, language: "en", theme: "dark"});
    api.HubView.mockResolvedValue(view);
});

async function openLauncher() {
    const user = userEvent.setup();
    render(<Launcher/>);
    await screen.findByRole("button", {name: "Éditeur"});
    const search = screen.getByRole("textbox", {name: "Search apps"});
    return {user, search};
}

it("searches all groups and uncatalogued apps and launches the first match with Enter", async () => {
    const {user, search} = await openLauncher();
    expect(search).toHaveFocus();
    expect(screen.queryByRole("button", {name: "7-Zip"})).not.toBeInTheDocument();
    await user.type(search, "app");
    const results = within(screen.getByRole("region", {name: "Apps"}));
    expect(results.getAllByRole("button")).toHaveLength(9);
    await user.keyboard("{Enter}");
    expect(api.HubLaunch).toHaveBeenLastCalledWith("app-1");

    await user.clear(search);
    await user.type(search, "7");
    expect(results.getByRole("button", {name: "7-Zip"})).toBeInTheDocument();
    expect(results.getByRole("button", {name: "App 7"})).toBeInTheDocument();
    await user.type(search, "-zip{Enter}");
    expect(api.HubLaunch).toHaveBeenLastCalledWith("zip");

    await user.clear(search);
    await user.type(search, "EDITEUR");
    expect(results.getByRole("button", {name: "Éditeur"})).toBeInTheDocument();
});

it("switches groups with a bare digit outside an empty search and with Alt while searching", async () => {
    const {user, search} = await openLauncher();
    await user.tab();
    await user.keyboard("7");
    expect(screen.getByRole("button", {name: "Group 7 (1)"})).toHaveAttribute("aria-pressed", "true");
    await user.type(search, "7");
    await user.keyboard("{Alt>}1{/Alt}");
    expect(search).toHaveValue("");
    expect(search).toHaveFocus();
    expect(screen.getByRole("button", {name: "Other (1)"})).toHaveAttribute("aria-pressed", "true");
});

it("reaches every group with Tab and with arrows", async () => {
    const {user} = await openLauncher();
    const groups = within(screen.getByRole("navigation", {name: "App groups"})).getAllByRole("button");
    for (const chip of groups) {
        await user.tab();
        expect(chip).toHaveFocus();
    }
    await user.keyboard("{ArrowRight}");
    expect(groups[0]).toHaveFocus();
    for (const chip of groups.slice(1)) {
        await user.keyboard("{ArrowRight}");
        expect(chip).toHaveFocus();
        expect(chip).toHaveAttribute("aria-pressed", "true");
    }
    await user.keyboard("{ArrowUp}");
    expect(groups[8]).toHaveFocus();
});

it("opens WinForge from the count badge and hides the launcher with Escape", async () => {
    const {user} = await openLauncher();
    await user.click(screen.getByRole("button", {name: "1 to catalog"}));
    expect(api.HubOpenMain).toHaveBeenCalledOnce();
    await user.keyboard("{Escape}");
    expect(api.HubHide).toHaveBeenCalledOnce();
});

it("reloads the view, clears the query and focuses search when shown again", async () => {
    const {user, search} = await openLauncher();
    await user.type(search, "zip");
    await user.tab();
    expect(search).not.toHaveFocus();
    api.HubView.mockResolvedValue({...view, uncatalogued: []});
    emit.hubShow();
    expect(search).toHaveValue("");
    expect(search).toHaveFocus();
    await screen.findByRole("button", {name: "0 to catalog"});
});

it("imports Start Menu groups and reloads the view after refresh", async () => {
    api.HubImportAvailable.mockResolvedValue(true);
    const {user, search} = await openLauncher();
    api.HubImportAvailable.mockResolvedValue(false);
    await user.click(screen.getByRole("button", {name: "Import Start Menu groups"}));
    expect(api.HubImport).toHaveBeenCalledOnce();
    await waitFor(() => expect(screen.queryByRole("button", {name: "Import Start Menu groups"})).not.toBeInTheDocument());
    expect(search).toHaveFocus();
    api.HubView.mockResolvedValue({...view, uncatalogued: []});
    await user.click(screen.getByRole("button", {name: "Refresh"}));
    expect(api.HubRefresh).toHaveBeenCalledOnce();
    await screen.findByRole("button", {name: "0 to catalog"});
});

it.each([
    ["en", "dark", "Search apps", "Other (1)", "1 to catalog", "hotkey-invalid", /The saved shortcut is invalid/],
    ["es", "light", "Buscar aplicaciones", "Otros (1)", "1 por catalogar", "hotkey-taken", /Otra aplicación está usando el atajo/],
    ["es", "dark", "Buscar aplicaciones", "Otros (1)", "1 por catalogar", "hotkey-unavailable", /El atajo del lanzador no está disponible/],
] as const)("labels controls and warnings in %s with the %s theme", async (language, theme, search, group, badge, code, message) => {
    save({...DEFAULTS, language, theme});
    api.HubProblem.mockResolvedValue(code);
    render(<Launcher/>);
    expect(await screen.findByText(message)).toBeInTheDocument();
    expect(screen.getByRole("main")).toBeInTheDocument();
    expect(screen.getByRole("textbox", {name: search})).toHaveFocus();
    expect(screen.getByRole("button", {name: group})).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("button", {name: badge})).toBeInTheDocument();
    expect(document.documentElement).toHaveAttribute("lang", language);
    expect(document.documentElement).toHaveAttribute("data-theme", theme);
});

it("keeps launcher text and placeholder contrast at WCAG AA in both themes", () => {
    const css = readFileSync(resolve(__dirname, "../style.css"), "utf8");
    const luminance = (hex: string) => {
        const [r, g, b] = hex.match(/../g)!.map((pair) => {
            const value = Number.parseInt(pair, 16) / 255;
            return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
        });
        return r * 0.2126 + g * 0.7152 + b * 0.0722;
    };
    for (const theme of ["dark", "light"]) {
        const block = css.split(`[data-theme=${theme}] {`)[1].split("}")[0];
        const token = (name: string) => luminance(block.match(new RegExp(`--${name}: #([\\da-f]{6});`, "i"))![1]);
        for (const [ink, surface] of [["text", "bg"], ["text", "surface"], ["text", "surface2"], ["muted", "surface"]]) {
            const colors = [token(ink), token(surface)];
            expect((Math.max(...colors) + 0.05) / (Math.min(...colors) + 0.05)).toBeGreaterThanOrEqual(4.5);
        }
    }
});
