import packageJson from "../../package.json";

const currentYear = new Date().getFullYear();

export const APP_CONFIG = {
  name: "Hefesto",
  version: packageJson.version,
  copyright: `© ${currentYear}, Hefesto.`,
  meta: {
    title: "Hefesto — Autonomous Penetration Testing Console",
    description: "Console for the LLM-driven autonomous penetration testing system",
  },
};
