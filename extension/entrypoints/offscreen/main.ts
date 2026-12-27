import type { Sound } from "@/lib/sound";
// What the site plays when it refuses something.
import errorSound from "../../../frontend/public/no_use.mp3";

browser.runtime.onMessage.addListener((message: { sound?: Sound }) => {
    if (message.sound === "saved") playSaved();
    if (message.sound === "error") void new Audio(errorSound).play();
});

/** Two soft notes going up. */
function playSaved() {
    const context = new AudioContext();
    for (const [index, frequency] of [660, 990].entries()) {
        const start = context.currentTime + 0.02 + index * 0.09;
        const note = new OscillatorNode(context, { type: "sine", frequency });
        const volume = new GainNode(context, { gain: 0 });
        volume.gain.setValueAtTime(0, start);
        volume.gain.linearRampToValueAtTime(0.15, start + 0.01);
        volume.gain.exponentialRampToValueAtTime(0.001, start + 0.25);
        note.connect(volume).connect(context.destination);
        note.start(start);
        note.stop(start + 0.25);
        if (index === 1) note.onended = () => void context.close();
    }
}
