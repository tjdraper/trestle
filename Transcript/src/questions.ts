import { asArray, asRecord, asString, type JsonRecord } from "./json.ts";

// A form's fields read as questions, as the apps' bars read them (FormQuestion in TrestleKit), so the
// record of a form names the same questions the person answered.

export interface Question {
    id: string;
    header: string | undefined;
    text: string;
    choices: { id: string; title: string }[];
    // The free-text field that goes with a question's choices, as the Claude adapter sends each
    // AskUserQuestion question's "Other" box.
    otherId: string | undefined;
}

const otherSuffix = "_custom";

function choices(schema: JsonRecord | undefined): { id: string; title: string }[] | undefined {
    for (const key of ["oneOf", "anyOf"]) {
        const options = schema?.[key];
        if (Array.isArray(options)) {
            return options.flatMap((option) => {
                const record = asRecord(option);
                const id = asString(record?.const);
                return id === undefined ? [] : [{ id, title: asString(record?.title) ?? id }];
            });
        }
    }
    const values = schema?.enum;
    if (!Array.isArray(values)) {
        return undefined;
    }
    const names = asArray(schema?.enumNames);
    return values.flatMap((value, index) => {
        const id = asString(value);
        return id === undefined ? [] : [{ id, title: asString(names[index]) ?? id }];
    });
}

function choicesOf(property: JsonRecord | undefined): { id: string; title: string }[] {
    return choices(property) ?? (property?.type === "array" ? choices(asRecord(property.items)) : undefined) ?? [];
}

export function formQuestions(request: JsonRecord): Question[] {
    const properties = asRecord(asRecord(request.requestedSchema)?.properties) ?? {};
    // Keys like `question_10` come after `question_9`.
    const keys = Object.keys(properties).sort((a, b) => a.localeCompare(b, undefined, { numeric: true }));
    const others = new Set(
        keys.filter((key) => key.endsWith(otherSuffix) && choicesOf(asRecord(properties[key.slice(0, -otherSuffix.length)])).length > 0),
    );
    const fields = keys.filter((key) => !others.has(key));
    const message = asString(request.message);
    return fields.map((id) => {
        const property = asRecord(properties[id]);
        const header = asString(property?.title);
        const other = id + otherSuffix;
        return {
            id,
            header,
            text: asString(property?.description) ?? (fields.length === 1 ? message : undefined) ?? header ?? id,
            choices: choicesOf(property),
            otherId: others.has(other) ? other : undefined,
        };
    });
}

const list = new Intl.ListFormat("en", { type: "conjunction" });

// A question's answer in words, from an accepted form's content, or undefined when it was left blank.
export function answerText(question: Question, content: JsonRecord): string | undefined {
    const value = content[question.id];
    const own = asString(question.otherId ? content[question.otherId] : undefined)?.trim();
    if (question.choices.length > 0) {
        const picked = (Array.isArray(value) ? value : [value])
            .map((pick) => (typeof pick === "string" ? (question.choices.find((choice) => choice.id === pick)?.title ?? pick) : undefined))
            .filter((title): title is string => title !== undefined && title !== "");
        const all = own ? [...picked, own] : picked;
        return all.length > 0 ? list.format(all) : undefined;
    }
    if (typeof value === "string") {
        return value === "" ? undefined : value;
    }
    if (typeof value === "number") {
        return String(value);
    }
    if (typeof value === "boolean") {
        return value ? "Yes" : "No";
    }
    return undefined;
}

// The questions of Claude Code's AskUserQuestion tool, from its input.
export function askedQuestions(rawInput: unknown): Question[] {
    return asArray(asRecord(rawInput)?.questions).flatMap((entry, index) => {
        const question = asRecord(entry);
        const text = asString(question?.question);
        return text === undefined ? [] : [{ id: String(index), header: asString(question?.header), text, choices: [], otherId: undefined }];
    });
}

// Each question's answer from the tool's result, which is all a stored session keeps of them: Claude
// Code tells the model `"question"="answer", …`. Empty when the person answered nothing.
export function toolAnswers(result: string): Map<string, string> {
    const answers = new Map<string, string>();
    for (const match of result.matchAll(/"((?:[^"\\]|\\.)*)"="((?:[^"\\]|\\.)*)"/g)) {
        const [, question, answer] = match;
        if (question !== undefined && answer !== undefined) {
            answers.set(question, answer);
        }
    }
    return answers;
}
