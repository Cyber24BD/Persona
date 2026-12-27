import { mount } from "svelte";
import "./app.css";
import App from "./App.svelte";
import { installKeyboardViewport } from "./lib/keyboard";
import { installPrettySelect } from "./lib/stores/prettySelect.svelte";

installKeyboardViewport();
installPrettySelect();
mount(App, { target: document.getElementById("app")! });
