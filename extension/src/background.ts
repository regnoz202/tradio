import { browserApi } from "./browserApi";
import { TradioClient } from "./client";
import { Handoff } from "./handoff";
import type { ExtensionSettings } from "./logic";

const menuId = "download-with-tradio";
const api = browserApi();
const client = new TradioClient((input, init) => fetch(input, init));
const handoff = new Handoff(api, client, navigator.userAgent);

type Message =
  | { type: "status" }
  | { type: "settings" }
  | { type: "saveSettings"; settings: Partial<ExtensionSettings> }
  | { type: "clearError" };

async function createMenu(): Promise<void> {
  await api.contextMenus.removeAll();
  api.contextMenus.create({ id: menuId, title: api.i18n.getMessage("menuDownloadWithTradio"), contexts: ["link"] });
}

async function handleMessage(message: Message): Promise<unknown> {
  switch (message.type) {
    case "status":
      return handoff.status();
    case "settings":
      return handoff.settings();
    case "saveSettings":
      return handoff.saveSettings(message.settings);
    case "clearError":
      return handoff.clearError();
  }
}

api.runtime.onInstalled.addListener(() => void createMenu());
api.runtime.onStartup.addListener(() => void createMenu());

api.downloads.onCreated.addListener((item) => {
  void handoff.onCreated(item);
});

api.contextMenus.onClicked.addListener((info) => {
  if (info.menuItemId === menuId && info.linkUrl) {
    void handoff.sendLink(info.linkUrl, info.pageUrl);
  }
});

api.runtime.onMessage.addListener((message, _sender, respond) => {
  handleMessage(message as Message).then(respond, (error: unknown) => respond({ error: String(error) }));
  return true;
});
