"use client";
import { useEffect, useState } from "react";
import { Conversion, findConversion } from "@/lib/image/imageFormats";

/** What the server will convert a file to, or undefined if it stays as it is. */
export default function useConversion(file: File): Conversion | undefined {
    const [result, setResult] = useState<{ file: File; conversion?: Conversion }>();
    useEffect(() => {
        let active = true;
        findConversion(file).then(
            (conversion) => active && setResult({ file, conversion }),
            (error) => console.warn("Could not read the image format", error),
        );
        return () => { active = false; };
    }, [file]);
    return result?.file === file ? result.conversion : undefined;
}
