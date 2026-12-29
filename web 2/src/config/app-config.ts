import packageJson from "../../package.json";

const currentYear = new Date().getFullYear();

export const APP_CONFIG = {
  name: "HEFESTO",
  version: packageJson.version,
  copyright: `© ${currentYear}, HEFESTO.`,
  meta: {
    title: "HEFESTO — Autonomous Penetration Testing Console",
    description: "Console for the LLM-driven autonomous penetration testing system",
  },
};
