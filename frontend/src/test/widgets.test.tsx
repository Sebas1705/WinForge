import {render, screen, waitFor, within} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {beforeEach, describe, expect, it, vi} from "vitest";
import {setLang} from "../lib/i18n";
import type {WidgetCard, WidgetsState} from "../lib/widgets";
import {Widgets} from "../views/Widgets";
import {api, resetApi} from "./apiMock";

vi.mock("../api", async () => (await import("./apiMock")).moduleMock);

const card: WidgetCard = {on: false, x: 0, y: 0, placed: false, scale: 1, accent: "#f472b6", title: "", rows: 4,
    folders: [], drives: [], onlyChanged: false, warnAt: 85, criticalAt: 95, include: null, exclude: null, filter: "runner-", hidden: null,
    hideUsage: false, hideOllama: false, hideClaude: false, click: "open", autoRestart: false};
const state = (part: Partial<WidgetsState> = {}): WidgetsState => ({
    config: {version: 1, language: "en", cards: {disks: card, projects: {...card, folders: ["D:\\code"]}, github: card, monitor: card}},
    installed: true, drives: ["C:", "D:"], otherSkins: [], ...part,
});

beforeEach(() => {
    resetApi();
    setLang("en");
    api.WidgetsState.mockResolvedValue(state());
    api.WidgetsSave.mockResolvedValue(undefined);
    api.PickFolder.mockResolvedValue("D:\\more");
});

describe("widgets page", () => {
    it.each([
        ["en", "Click on a row", "Open", "Stop", "Restart just this once", "Restart containers that stop by themselves", "Save and apply"],
        ["es", "Al hacer clic en una fila", "Abrir", "Parar", "Reiniciar solo ahora", "Reiniciar solos los que se paren", "Guardar y aplicar"],
    ] as const)("saves the container controls in %s", async (lang, click, open, stop, restart, autoRestart, save) => {
        setLang(lang);
        const base = state();
        api.WidgetsState.mockResolvedValue(state({
            config: {...base.config, cards: {...base.config.cards, docker: card, runners: card}},
        }));
        const user = userEvent.setup();
        render(<Widgets onInstallRainmeter={() => {}}/>);
        const docker = within(await screen.findByRole("group", {name: "Docker"}));
        const runners = within(screen.getByRole("group", {name: "CI runners"}));
        expect(screen.getAllByRole("combobox", {name: click})).toHaveLength(2);
        expect(screen.getAllByRole("checkbox", {name: autoRestart})).toHaveLength(2);
        const select = docker.getByRole("combobox", {name: click});
        expect(select).toHaveValue("open");
        for (const name of [open, stop, restart]) expect(docker.getByRole("option", {name})).toBeInTheDocument();
        expect(docker.getByRole("checkbox", {name: autoRestart})).not.toBeChecked();
        await user.selectOptions(select, "stop");
        await user.selectOptions(runners.getByRole("combobox", {name: click}), "restart");
        await user.click(docker.getByRole("checkbox", {name: autoRestart}));
        await user.click(screen.getByRole("button", {name: save}));
        await waitFor(() => expect(api.WidgetsSave).toHaveBeenCalledOnce());
        expect(api.WidgetsSave.mock.calls[0][0].cards).toMatchObject({
            docker: {click: "stop", autoRestart: true},
            runners: {click: "restart", autoRestart: false},
        });
    });

    it("saves each new card's own options", async () => {
        const user = userEvent.setup();
        render(<Widgets onInstallRainmeter={() => {}}/>);
        await user.type(await screen.findByRole("textbox", {name: "Leave out"}), "acme, me/old");
        await user.click(screen.getByRole("checkbox", {name: "Graphics card"}));
        await user.click(screen.getByRole("button", {name: "Save and apply"}));
        await waitFor(() => expect(api.WidgetsSave).toHaveBeenCalled());
        const saved = api.WidgetsSave.mock.calls[0][0].cards;
        expect(saved.github.exclude).toEqual(["acme", "me/old"]);
        expect(saved.monitor.hidden).toEqual(["gpu"]);
    });

    it("saves what the person chose", async () => {
        const user = userEvent.setup();
        render(<Widgets onInstallRainmeter={() => {}}/>);
        await user.click(await screen.findByRole("checkbox", {name: "Show Storage"}));
        await user.click(screen.getByRole("checkbox", {name: "D:"}));
        await user.click(screen.getByRole("button", {name: "Add a folder with projects"}));
        await user.click(screen.getByRole("button", {name: "Save and apply"}));
        await waitFor(() => expect(api.WidgetsSave).toHaveBeenCalled());
        const saved = api.WidgetsSave.mock.calls[0][0];
        expect(saved.cards.disks).toMatchObject({on: true, drives: ["C:"]});
        expect(saved.cards.projects.folders).toEqual(["D:\\code", "D:\\more"]);
    });

    it("keeps what is being edited when it takes the positions", async () => {
        api.WidgetsKeepPositions.mockResolvedValue(undefined);
        const user = userEvent.setup();
        render(<Widgets onInstallRainmeter={() => {}}/>);
        await user.click(await screen.findByRole("checkbox", {name: "Show Storage"}));
        await user.click(screen.getByRole("button", {name: "Keep current positions"}));
        await waitFor(() => expect(api.WidgetsState).toHaveBeenCalledTimes(2));
        expect(screen.getByRole("checkbox", {name: "Show Storage"})).toBeChecked();
    });

    it("lets a negative position be typed", async () => {
        const user = userEvent.setup();
        render(<Widgets onInstallRainmeter={() => {}}/>);
        const [x] = await screen.findAllByRole("spinbutton", {name: "Horizontal position"}).then((all) => [all[2]]);
        await user.clear(x);
        await user.type(x, "-1200");
        await user.click(screen.getByRole("button", {name: "Save and apply"}));
        await waitFor(() => expect(api.WidgetsSave).toHaveBeenCalled());
        expect(api.WidgetsSave.mock.calls[0][0].cards.disks).toMatchObject({x: -1200, placed: true});
    });

    it("previews an import before replacing anything", async () => {
        api.WidgetsPreviewImport.mockResolvedValue({file: "w.json", cards: ["disks"], missing: ["Q:"]});
        api.WidgetsImport.mockResolvedValue(undefined);
        const user = userEvent.setup();
        render(<Widgets onInstallRainmeter={() => {}}/>);
        await user.click(await screen.findByRole("button", {name: "Import…"}));
        expect(await screen.findByText("Not on this PC: Q:")).toBeInTheDocument();
        expect(api.WidgetsImport).not.toHaveBeenCalled();
        await waitFor(() => expect(screen.getByRole("button", {name: "Replace my settings"})).toHaveFocus());
        await user.click(screen.getByRole("button", {name: "Replace my settings"}));
        await waitFor(() => expect(api.WidgetsImport).toHaveBeenCalled());
    });

    it("offers Rainmeter, names other skins and shows errors", async () => {
        api.WidgetsState.mockResolvedValue(state({installed: false, otherSkins: ["illustro\\Clock"]}));
        api.WidgetsSave.mockRejectedValue("Rainmeter is not installed");
        const install = vi.fn();
        const user = userEvent.setup();
        render(<Widgets onInstallRainmeter={install}/>);
        await user.click(await screen.findByRole("button", {name: "Install Rainmeter"}));
        expect(install).toHaveBeenCalled();
        expect(screen.getByRole("note")).toHaveTextContent("illustro\\Clock");
        await user.click(screen.getByRole("button", {name: "Save and apply"}));
        expect(await screen.findByRole("alert")).toHaveTextContent("Rainmeter is not installed");
    });

    it.each([["en", "Save and apply", "Colour"], ["es", "Guardar y aplicar", "Color"]] as const)(
        "labels every control in %s", async (lang, save, colour) => {
            setLang(lang);
            const {container} = render(<Widgets onInstallRainmeter={() => {}}/>);
            await screen.findByRole("button", {name: save});
            expect(screen.getAllByLabelText(colour)).toHaveLength(4);
            for (const control of container.querySelectorAll<HTMLInputElement>("input, select")) {
                expect(control.labels?.length, control.outerHTML).toBeGreaterThan(0);
            }
        });
});
