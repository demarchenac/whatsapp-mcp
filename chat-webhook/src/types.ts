export type JsonValue =
	| null
	| boolean
	| number
	| string
	| JsonValue[]
	| { [key: string]: JsonValue };
export type Awaitable<Value> = Value | Promise<Value>;
export type Next = () => Promise<void>;

export interface ChatRequest {
	readonly id: string;
	readonly channel: string;
	readonly chatId: string;
	text: string;
	occurredAt: string;
	readonly replyTo?: string;
	metadata?: Record<string, JsonValue>;
}

export interface ChatReply {
	text: string;
	replyTo?: string;
	metadata?: Record<string, JsonValue>;
}

export interface ExternalReference {
	id: string;
	url?: string;
}

export interface Receipt {
	id: string;
}

export type JobStatus =
	| "queued"
	| "running"
	| "waiting"
	| "formatting"
	| "ready"
	| "delivering"
	| "completed"
	| "uncertain"
	| "failed";

export interface Lease {
	token: string;
	until: number;
}

export interface Delivery extends ChatReply {
	id: string;
	jobId: string;
	channel: string;
	chatId: string;
	status: "pending" | "delivering" | "sent" | "uncertain";
	lease?: Lease;
	receipt?: Receipt;
}

export interface Job<Result extends JsonValue = JsonValue> {
	id: string;
	request: ChatRequest;
	status: JobStatus;
	createdAt: number;
	callbackToken: string;
	dedupeKey?: string;
	lease?: Lease;
	reference?: ExternalReference;
	result?: Result;
	deliveries?: Delivery[];
	error?: string;
}

export type Outcome =
	| { status: "ignored"; reason: string }
	| { status: "accepted"; jobId: string }
	| { status: "duplicate"; jobId: string; reference?: ExternalReference }
	| { status: JobStatus; jobId: string; reference?: ExternalReference };

export interface RequestContext {
	queued: boolean;
	dedupeKey?: string;
	outcome?: Outcome;
	ignore(reason: string): void;
	isGenerated(request: ChatRequest): boolean;
}

export interface ResultContext<Result extends JsonValue> {
	jobId: string;
	result: Result;
	messages?: ChatReply[];
}

export interface ResponseContext {
	jobId: string;
	messages: ChatReply[];
}

export type Middleware<Context> = (
	request: ChatRequest,
	context: Context,
	next: Next,
) => Awaitable<void>;
export type RequestMiddleware = Middleware<RequestContext>;
export type ResultMiddleware<Result extends JsonValue> = Middleware<
	ResultContext<Result>
>;
export type ResponseMiddleware = Middleware<ResponseContext>;

export interface Plugin<Result extends JsonValue = JsonValue> {
	name: string;
	request?: RequestMiddleware;
	result?: ResultMiddleware<Result>;
	response?: ResponseMiddleware;
}

export interface RequestPlugin {
	name: string;
	request: RequestMiddleware;
}
export interface ResponsePlugin {
	name: string;
	response: ResponseMiddleware;
}

export interface HandlerContext {
	jobId: string;
	callbackToken: string;
	reference?: ExternalReference;
	heartbeat(): void;
}

export class DeferredResult {
	constructor(public readonly reference?: ExternalReference) {}
}

export function deferred(reference?: ExternalReference): DeferredResult {
	return new DeferredResult(reference);
}

export type Handler<Result extends JsonValue> = (
	request: ChatRequest,
	context: HandlerContext,
) => Awaitable<Result | DeferredResult>;

export interface ChannelAdapter {
	send(delivery: Delivery): Promise<Receipt>;
	reconcile?(delivery: Delivery): Promise<Receipt | undefined>;
}

export interface ErrorContext {
	request: ChatRequest;
	jobId?: string;
}
