import {render, screen, waitFor} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {beforeEach, describe, expect, it, vi} from "vitest";
import {setLang} from "../lib/i18n";
import type {ProfileInfo} from "../lib/model";
import type {WidgetCard} from "../lib/widgets";
import {ProfileWidgets} from "../views/profiles/ProfileWidgets";
import {api, resetApi} from "./apiMock";

vi.mock("../api", async () => (await import("./apiMock")).moduleMock);

const profile = (part: Partial<ProfileInfo> = {}): ProfileInfo =>
    ({id: "mine", name: "Mine", builtin: false, resolved: [], resolvedRecipes: [], changes: 0, ...part});
const carrying = profile({widgets: {version: 1, language: "en", cards: {disks: {on: true} as WidgetCard}}});

beforeEach(() => {
    resetApi();
    setLang("en");
    api.WidgetsToProfile.mockResolvedValue(true);
    api.WidgetsImport.mockResolvedValue(undefined);
    api.WidgetsPreviewProfile.mockResolvedValue({file: "Mine", cards: ["disks"], missing: []});
});

describe("widgets of a profile", () => {
    it("applies nothing before the person confirms", async () => {
        const user = userEvent.setup();
        const say = vi.fn();
        render(<ProfileWidgets profile={carrying} say={say} onChanged={() => {}}/>);
        expect(screen.getByText("Desktop widgets in this profile: Storage")).toBeInTheDocument();
        await user.click(screen.getByRole("button", {name: "Apply its widgets"}));
        expect(api.WidgetsImport).not.toHaveBeenCalled();
        await user.click(await screen.findByRole("button", {name: "Replace my settings"}));
        await waitFor(() => expect(api.WidgetsImport).toHaveBeenCalled());
    });

    it("saves into a profile that has none", async () => {
        const user = userEvent.setup();
        const changed = vi.fn();
        render(<ProfileWidgets profile={profile()} say={() => {}} onChanged={changed}/>);
        expect(screen.queryByRole("button", {name: "Apply its widgets"})).not.toBeInTheDocument();
        await user.click(screen.getByRole("button", {name: "Save my widgets in this profile"}));
        await waitFor(() => expect(changed).toHaveBeenCalled());
        expect(api.WidgetsToProfile).toHaveBeenCalledWith("mine", true);
    });

    it("says why nothing was saved", async () => {
        api.WidgetsToProfile.mockResolvedValue(false);
        const user = userEvent.setup();
        const say = vi.fn();
        const changed = vi.fn();
        render(<ProfileWidgets profile={profile()} say={say} onChanged={changed}/>);
        await user.click(screen.getByRole("button", {name: "Save my widgets in this profile"}));
        await waitFor(() => expect(say).toHaveBeenCalledWith("Turn a widget on first."));
        expect(changed).not.toHaveBeenCalled();
    });

    it("stays out of the built-in profiles", () => {
        const {container} = render(<ProfileWidgets profile={profile({builtin: true})} say={() => {}} onChanged={() => {}}/>);
        expect(container).toBeEmptyDOMElement();
    });
});
