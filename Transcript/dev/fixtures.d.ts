declare module "virtual:fixtures" {
    const fixtures: {
        name: string;
        exchange: { connection: string; from: string; message: unknown }[];
    }[];
    export default fixtures;
}
