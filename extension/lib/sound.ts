export type Sound = "saved" | "error";

/** Plays a sound from the background, which has no audio of its own. */
export async function playSound(sound: Sound): Promise<void> {
    try {
        // The browser closes the page some time after the last sound.
        if (!(await browser.offscreen.hasDocument())) {
            await browser.offscreen.createDocument({
                url: "/offscreen.html",
                reasons: ["AUDIO_PLAYBACK"],
                justification: "Tells if an image was saved.",
            });
        }
        await browser.runtime.sendMessage({ sound });
    } catch (error) {
        // Two sounds at once can both open the page. One is enough.
        console.debug("No sound:", error);
    }
}
