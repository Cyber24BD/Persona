import { mount } from "svelte";
import "./app.css";
import App from "./App.svelte";
import { installKeyboardViewport } from "./lib/keyboard";

installKeyboardViewport();
mount(App, { target: document.getElementById("app")! });
