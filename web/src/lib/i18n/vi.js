import { Difficulty, GameEndReason, RejectReason } from '$lib/proto/oanquan/v1/game_pb.js';

/**
 * Every user-facing string in the app. Nothing outside this file writes
 * Vietnamese prose, which is what lets the server send UI keys such as
 * "room_not_found" instead of sentences.
 */
export const t = {
	appName: 'Ô ăn quan',
	tagline: 'Trò chơi dân gian: rải sỏi, ăn quân, giành phần hơn',
	skipToContent: 'Tới nội dung chính',

	// Document titles. One per screen, so the tab strip, the browser history
	// and a screen reader's page announcement say which screen this is.
	titleHome: 'Ô ăn quan — trò chơi dân gian Việt Nam',
	titleBot: 'Chơi với máy · Ô ăn quan',
	titleLocal: 'Hai người một máy · Ô ăn quan',
	titleOnline: 'Đấu trực tuyến · Ô ăn quan',
	titleRoom: 'Phòng {code} · Ô ăn quan',
	titleRules: 'Luật chơi · Ô ăn quan',

	nicknameLabel: 'Tên của bạn',
	nicknamePlaceholder: 'Nhập tên hiển thị',
	nicknameHint: 'Tối đa 20 ký tự. Để trống sẽ là “Người chơi”.',
	nicknameNeeded: 'Nhập tên của bạn rồi bấm vào phòng.',

	howToPlay:
		'Bốc hết sỏi trong một ô của mình, rải từng viên theo một chiều. Rải hết mà gặp một ô trống rồi đến ô có sỏi thì ăn. Hết ván, ai nhiều hơn người đó thắng.',

	modeBot: 'Chơi với máy',
	modeBotHint: 'Ba mức: Dễ, Vừa, Khó',
	modeOnline: 'Đấu trực tuyến',
	modeOnlineHint: 'Ghép ngẫu nhiên hoặc mời bạn bằng mã phòng',
	modeLocal: 'Hai người một máy',
	modeLocalHint: 'Chuyền máy cho nhau, không cần mạng riêng',
	chooseMode: 'Chọn cách chơi',

	difficultyLabel: 'Độ khó',
	startBot: 'Bắt đầu ván',
	startLocal: 'Bày bàn và bắt đầu',
	localIntro:
		'Hai người ngồi cùng một máy. Bàn giữ nguyên một chiều, ai đến lượt thì bấm vào hàng của mình.',
	botIntro: 'Chọn độ khó rồi vào ván. Ai đi trước sẽ được bốc thăm ngẫu nhiên.',
	starting: 'Đang bày bàn…',

	back: 'Quay lại',
	dismiss: 'Bỏ qua',
	home: 'Về trang chủ',
	rematch: 'Chơi lại',
	leaveGame: 'Rời ván',
	// Contains the label the unarmed button carries, so the control reads as
	// the same control asking again. Leaving always loses, so it says so.
	leaveGameSure: 'Rời ván là thua. Bấm lần nữa',
	leaveSoloSure: 'Rời ván? Bấm lần nữa',
	moveNotSent: 'Chưa gửi được nước đi vì mất kết nối. Đang kết nối lại…',

	yourTurn: 'Đến lượt bạn',
	playerTurn: 'Đến lượt {name}',
	sowing: 'Đang rải sỏi…',
	autoPlayed: 'Hết giờ, máy chủ đã đi thay',
	choosePrompt: 'Chọn một ô đang sáng trên hàng của bạn',
	choosePromptLocal: 'Chọn một ô đang sáng trên hàng của {name}',
	chooseDirection: 'Rải {count} viên theo chiều nào?',
	waitingForMove: 'Đang chờ máy chủ…',
	directionLeft: 'Sang trái',
	directionRight: 'Sang phải',
	directionLabelLeft: 'Rải {count} viên sang trái',
	directionLabelRight: 'Rải {count} viên sang phải',

	you: 'Bạn',
	localPlayer1: 'Người chơi 1',
	localPlayer2: 'Người chơi 2',
	seatA: 'Bên A',
	seatB: 'Bên B',
	someone: 'Người chơi',

	capturedLabel: 'Đã ăn',
	debtLabel: 'Nợ',

	boardLabel: 'Bàn ô ăn quan',
	squareDan: 'Ô dân số {n}, {count} viên sỏi',
	squareQuan: 'Ô quan số {n}, {count} viên sỏi, có hòn quan',
	squareQuanGone: 'Ô quan số {n}, {count} viên sỏi, đã mất hòn quan',
	squareCanChoose: ', có thể chọn',
	squareChosen: ', đang chọn',

	// The live region. One sentence per finished turn, never one per stone.
	announceCapture: '{name} ăn {points} điểm.',
	announceCaptureQuan: '{name} ăn {points} điểm, có cả hòn quan.',
	announceNoCapture: '{name} đã đi, không ăn được gì.',
	announceAuto: 'Hết giờ, máy chủ đi thay {name}.',
	announceSpread: 'Có một hàng hết sỏi nên được rải lại.',

	secondsLeft: '{n} giây',
	yourTimeLeft: 'Còn {n} giây cho lượt của bạn',
	connecting: 'Đang kết nối…',
	connected: 'Đã kết nối',
	reconnecting: 'Mất kết nối, đang thử lại…',
	noConnection: 'Không có kết nối',
	connectStalled: 'Chưa kết nối được máy chủ. Kiểm tra mạng rồi thử lại.',
	cancelConnect: 'Huỷ',

	resultWinYou: 'Bạn thắng!',
	resultLoseYou: 'Bạn thua.',
	resultWinNamed: '{name} thắng!',
	resultDraw: 'Hòa!',
	resultForfeitYou: 'Bạn thắng vì đối thủ bỏ cuộc.',
	resultForfeitLose: 'Bạn thua vì đã bỏ cuộc.',
	resultForfeitNamed: '{name} thắng vì đối thủ bỏ cuộc.',
	breakdownTitle: 'Tính quân',
	breakdownForfeitTitle: 'Số quân lúc ván dừng',
	rowCaptured: 'Đã ăn',
	rowOnRow: 'Còn trên hàng',
	rowPaid: 'Trả nợ',
	rowReceived: 'Được trả nợ',
	rowNet: 'Tổng',
	uncountedLabel: 'Không tính',
	uncountedHint: 'Sỏi còn trong ô quan và hòn quan còn trên bàn không thuộc về ai.',

	theme: 'Giao diện',
	themeLight: 'Sáng',
	themeDark: 'Tối',

	onlineTitle: 'Đấu trực tuyến',
	onlineIntro: 'Chơi ngay với người lạ, tạo phòng cho bạn bè, hoặc nhập mã bạn được mời.',
	createRoom: 'Tạo phòng',
	joinRoom: 'Vào phòng',
	quickMatchHint: 'Ghép với người đang chờ, ván đầu tự bắt đầu',
	createRoomHint: 'Nhận mã sáu ký tự để gửi cho bạn bè',

	quickMatch: 'Chơi ngay',
	quickMatchWaiting: 'Đang tìm đối thủ…',
	quickMatchCancel: 'Hủy tìm trận',
	quickMatchNudge: 'Chưa có ai chờ.',
	quickMatchNudgeLink: 'Chơi với máy trong lúc đợi (sẽ rời hàng chờ)',
	roomCodeLabel: 'Mã phòng',
	roomCodePlaceholder: 'VD: K7M2QP',
	roomCodeHint: 'Sáu ký tự. Không phân biệt hoa thường.',
	roomCodeInvalid: 'Mã phòng gồm sáu ký tự.',
	roomCodeComposed: 'Mã phòng không có dấu. Hãy tắt bộ gõ tiếng Việt, hoặc dán mã vào.',
	copyCode: 'Sao chép mã',
	copyLink: 'Sao chép liên kết mời',
	shareLink: 'Chia sẻ',
	copied: 'Đã sao chép',
	copyFailed: 'Không sao chép được. Hãy chọn và sao chép thủ công.',
	inviteLinkLabel: 'Liên kết mời',
	leaveRoom: 'Rời phòng',
	shareInvite: 'Vào chơi ô ăn quan với tôi',

	chatTitle: 'Trò chuyện',
	chatPlaceholder: 'Nhắn tin…',
	chatEmpty: 'Chưa có tin nhắn nào.',
	chatUnread: '{n} tin mới',
	chatSend: 'Gửi',
	// Parenthesized rather than a second clause: "Đã rời phòng: hello" reads
	// as a sentence about the message, not a name standing in for one.
	chatAuthorLeft: '(đã rời phòng)',

	lobbyTitle: 'Phòng chờ',
	owner: 'Chủ phòng',
	guest: 'Khách',
	playerCount: '{n}/{max} người chơi',
	ready: 'Sẵn sàng',
	unready: 'Bỏ sẵn sàng',
	isReady: 'Đã sẵn sàng',
	notReady: 'Chưa sẵn sàng',
	startGame: 'Bắt đầu',
	emptySeat: 'Còn trống',
	offline: 'Mất kết nối',
	ownerStartsHint: 'Bạn là chủ phòng. Bắt đầu khi đối thủ đã sẵn sàng.',
	ownerNeedsMore: 'Cần {n} người mới bắt đầu được. Gửi mã phòng cho bạn bè!',
	guestReadyHint: 'Bấm sẵn sàng rồi chờ chủ phòng bắt đầu.',
	waitingForStart: 'Đang chờ chủ phòng bắt đầu…',
	ownerAway: 'Chủ phòng đang mất kết nối. Chờ một chút hoặc rời phòng.',
	unreadyToLeave: 'Bỏ sẵn sàng trước khi rời phòng.',

	playerDisconnected: '{name} mất kết nối…',
	playerDisconnectedSeconds: '({n}s)',

	rulesLink: 'Luật chơi',
	rulesIntro:
		'Ô ăn quan không có một bộ luật chung: mỗi vùng, mỗi nhà chơi một khác. Đây là luật của trò chơi này, và máy chủ áp dụng đúng như vậy.'
};

/**
 * The rules page, one entry per section. Kept in step with docs/rules.md: the
 * two say the same thing, and only the language differs.
 * @type {{ id: string, title: string, paragraphs: string[] }[]}
 */
export const rulesSections = [
	{
		id: 'quy-uoc',
		title: 'Quy ước riêng của trò chơi này',
		paragraphs: [
			'Các nguồn đều nói giống nhau về rải sỏi, bốc rải tiếp và ăn quân. Ba điều dưới đây là lựa chọn của trò chơi này chứ không phải luật dân gian, nên nơi khác có thể chơi khác: quan non (ô quan dưới 5 viên chưa được ăn); ô quan trống được tính là ô trống trước khi ăn; và sỏi trong ô quan cùng hòn quan còn trên bàn lúc tính quân không thuộc về ai. Từng điều được giải thích ở các phần sau.'
		]
	},
	{
		id: 'ban-choi',
		title: 'Bàn chơi',
		paragraphs: [
			'Bàn có 12 ô xếp thành vòng: hai hàng, mỗi hàng 5 ô dân, và hai ô quan ở hai đầu. Mỗi người sở hữu hàng ô dân của mình. Ô quan không thuộc về ai.',
			'Đầu ván, mỗi ô dân có 5 viên sỏi và mỗi ô quan có 1 hòn quan, tính bằng 10 điểm. Tổng cộng 70 điểm trên bàn.',
			'Ván đầu tiên trong một phòng, người đi trước được chọn ngẫu nhiên. Các ván sau trong cùng một phòng đấu trực tuyến thì hai người đi trước lần lượt. Bấm “Chơi lại” khi chơi với máy hoặc hai người một máy là mở một ván mới, nên người đi trước lại được chọn ngẫu nhiên.'
		]
	},
	{
		id: 'luot-di',
		title: 'Lượt đi',
		paragraphs: [
			'Đến lượt, bạn chọn một ô dân có sỏi trên hàng của mình và một chiều rải. Không được bốc từ ô quan. Chiều đã chọn giữ nguyên trong suốt lượt.',
			'Bạn bốc hết sỏi trong ô đó rồi rải từng viên vào các ô kế tiếp, kể cả ô quan. Nếu có từ 12 viên trở lên, ô vừa bốc cũng nhận lại sỏi. Hòn quan không bao giờ bị rải đi.',
			'Rải xong viên cuối, hãy nhìn ô ngay sau đó. Nếu là ô dân có sỏi, bạn bốc hết ô đó và rải tiếp, kể cả ô bên hàng đối thủ. Nếu là ô quan còn hòn quan hoặc còn sỏi, lượt kết thúc. Nếu là ô trống, xem phần “Ăn quân”.',
			'Viên cuối rơi vào trong ô quan không làm hết lượt: vẫn chỉ xét ô ngay sau nó. Ô trống là ô không có sỏi và không có hòn quan, nên một ô quan chỉ trống khi hòn quan của nó đã bị ăn và không còn sỏi.',
			'Ví dụ, từ thế đầu ván, A chọn ô 1 và rải ngược chiều kim đồng hồ: rải đến ô 6, bốc ô 7 rải tiếp và dừng ở ô 0. Ô 1 lúc này trống, nên A ăn 6 viên ở ô 2. Ô 3 còn sỏi nên hết lượt.'
		]
	},
	{
		id: 'an-quan',
		title: 'Ăn quân',
		paragraphs: [
			'Khi ô kế tiếp trống, hãy nhìn ô ngay sau ô trống đó. Nếu nó cũng trống thì lượt kết thúc: hai ô trống liền nhau không ăn được gì. Nếu nó có sỏi hoặc có hòn quan, bạn ăn hết ô đó, trừ trường hợp “quan non” dưới đây.',
			'Ăn xong, nếu ô tiếp theo lại trống thì xét tiếp theo cách như trên để ăn dây chuyền. Nếu ô tiếp theo không trống, lượt kết thúc: ăn xong không được bốc rải tiếp.',
			'Một ô quan trống cũng được tính là ô trống trước khi ăn, dù ở ngay sau khi rải hay ngay sau khi ăn. Ô quan còn hòn quan hoặc còn sỏi thì không phải ô trống và làm hết lượt. Ví dụ, ô 6 đã mất hòn quan và không còn sỏi, ô 4 có 1 viên, ô 7 có 3 viên: A rải ô 4 ngược chiều kim đồng hồ, viên sỏi rơi vào ô 5, ô 6 là ô trống, và A ăn 3 viên ở ô 7.',
			'Được ăn cả ô trên hàng của chính mình. Ô quan chỉ có thể bị ăn theo cách này, chứ không bao giờ được bốc rải.'
		]
	},
	{
		id: 'quan-non',
		title: 'Quan non',
		paragraphs: [
			'Ô quan có ít hơn 5 viên sỏi là “quan non”, chưa được ăn: lượt kết thúc mà không ăn được gì. Hòn quan không được tính vào 5 viên ấy, nên đầu ván cả hai ô quan đều là quan non. Luật này áp dụng cho mọi ô quan, kể cả ô đã mất hòn quan.',
			'Ăn một ô quan có từ 5 viên trở lên là lấy hết số sỏi trong đó, cộng thêm 10 điểm nếu còn hòn quan. Hòn quan đã bị ăn thì không bao giờ trở lại, nhưng ô đó vẫn nhận sỏi và có thể bị ăn lại khi đủ 5 viên.'
		]
	},
	{
		id: 'rai-lai',
		title: 'Hết sỏi trên hàng: rải lại và vay',
		paragraphs: [
			'Đầu lượt, nếu cả 5 ô dân của bạn đều trống, máy tự rải cho bạn mỗi ô 1 viên rồi bạn đi tiếp. Việc này không mất lượt.',
			'Sỏi được lấy từ phần bạn đã ăn trước. Nếu không đủ 5, phần thiếu được vay từ phần đối thủ đã ăn và ghi thành nợ của bạn. Hòn quan đã ăn được tính là 10 điểm trong phần đó, nên cũng dùng để rải được. Ăn được thêm trong ván cũng không trừ nợ: nợ chỉ được trả lúc tính quân cuối ván.',
			'Nếu cả hai bên cộng lại không đủ 5 điểm để rải, ván kết thúc ngay. Không có chuyện rải thiếu.'
		]
	},
	{
		id: 'ket-thuc',
		title: 'Khi nào hết ván',
		paragraphs: [
			'Ván kết thúc khi cả hai hòn quan đã bị ăn, dù trong ô quan có còn sỏi hay không. Luật lấy hòn quan làm mốc chứ không đợi hai ô quan trống hẳn, vì với quan non, người chơi cẩn thận sẽ không bao giờ rải cho ô đó đủ 5 viên.',
			'Để ván không kéo dài vô hạn, ván cũng kết thúc khi: một thế cờ lặp lại lần thứ ba ở đầu lượt (thế cờ gồm sỏi trong các ô, các hòn quan, phần đã ăn và người đến lượt, không tính nợ, và thế đầu ván được tính là lần thứ nhất); 60 lượt liên tiếp không có ai ăn hoặc rải lại; hoặc tổng cộng đã đủ 500 lượt.',
			'Đầu mỗi lượt, việc kiểm tra theo thứ tự: rải lại hoặc hết sỏi để rải, rồi lặp thế cờ, rồi 60 lượt, rồi 500 lượt. Vì vậy người vừa đủ 60 lượt mà hàng trống thì vẫn được rải lại và chơi tiếp.'
		]
	},
	{
		id: 'tinh-quan',
		title: 'Tính quân và thắng thua',
		paragraphs: [
			'Cuối ván, sỏi còn trên hàng dân của ai thuộc về người đó, cộng với phần đã ăn. Hai bên trừ nợ cho nhau trước, rồi người còn nợ trả phần chênh cho đối thủ, nhưng không trả quá số mình đang có: người có 3 mà nợ 5 thì trả 3 và còn 0.',
			'Sỏi còn trong ô quan, và hòn quan còn trên bàn khi ván dừng vì lặp thế, hết lượt hay hết sỏi để rải, không thuộc về ai. Màn hình kết quả ghi chúng ở dòng “không tính”. Đây là quy ước riêng của trò chơi này chứ không phải luật dân gian, vì không nguồn nào nói rõ.',
			'Ai có số quân cuối cùng cao hơn thì thắng, bằng nhau thì hòa. Hai số quân cộng với phần không tính luôn bằng 70, nên người thắng có thể có ít hơn 36 và ván hòa có thể thấp hơn 35-35: 30 và 28 với 12 viên còn trong ô quan thì 30 thắng; mỗi bên 30 với một hòn quan còn trên bàn thì hòa.'
		]
	},
	{
		id: 'bo-cuoc',
		title: 'Bỏ cuộc và mất kết nối',
		paragraphs: [
			'Rời khỏi một ván đấu trực tuyến đang chơi là thua, dù đang nhiều điểm hơn. Màn hình kết quả ghi “bỏ cuộc”, số quân chỉ để tham khảo chứ không quyết định thắng thua.',
			'Rớt mạng không mất chỗ ngay: máy chủ giữ ghế một lúc, quay lại kịp thì vào đúng ván đang chơi. Không quay lại kịp thì được tính là bỏ cuộc.',
			'Chơi với máy hoặc hai người một máy thì không có ai để nhận phần thắng, nên ván đơn giản là đóng lại khi người chơi đi mất.'
		]
	},
	{
		id: 'dong-ho',
		title: 'Đồng hồ khi đấu trực tuyến',
		paragraphs: [
			'Đấu trực tuyến, mỗi lượt có 30 giây. Hết giờ, máy chủ đi thay bằng một nước ngẫu nhiên hợp lệ. Thời gian rải sỏi trên màn hình không bị tính vào lượt. Đồng hồ vẫn chạy khi bạn mất kết nối.',
			'Chơi với máy và hai người một máy không có đồng hồ.'
		]
	},
	{
		id: 'ma-phong',
		title: 'Mã phòng và ghép trận',
		paragraphs: [
			'Người tạo phòng nhận một mã sáu ký tự để gửi cho bạn. Khách bấm sẵn sàng rồi chủ phòng bấm bắt đầu. Hết ván, cả hai quay về phòng chờ để chơi tiếp.',
			'Không có ai để mời thì bấm “Chơi ngay”: bạn được ghép với người kế tiếp cũng đang chờ, và ván đầu tự bắt đầu.'
		]
	}
];

/**
 * Bot difficulty labels, keyed by the proto enum.
 * @type {Record<number, string>}
 */
export const difficultyLabels = {
	[Difficulty.EASY]: 'Dễ',
	[Difficulty.MEDIUM]: 'Vừa',
	[Difficulty.HARD]: 'Khó'
};

/** The three difficulties offered, from easiest to hardest. */
export const difficultyOrder = [Difficulty.EASY, Difficulty.MEDIUM, Difficulty.HARD];

/**
 * What each level's bot actually does.
 * @type {Record<number, string>}
 */
export const difficultyHints = {
	[Difficulty.EASY]: 'Thấy ăn là ăn',
	[Difficulty.MEDIUM]: 'Nhìn trước vài nước',
	[Difficulty.HARD]: 'Tính rất xa'
};

/**
 * Why a move was refused.
 * @type {Record<number, string>}
 */
export const rejectMessages = {
	[RejectReason.UNSPECIFIED]: 'Nước đi không được chấp nhận.',
	[RejectReason.NOT_YOUR_TURN]: 'Chưa đến lượt bạn.',
	// The clock or the other device moved first, between the tap and the answer.
	[RejectReason.STALE_TURN]: 'Lượt vừa chuyển đi, nước này chưa được tính.',
	[RejectReason.ILLEGAL_MOVE]: 'Nước đi không hợp lệ.',
	[RejectReason.GAME_OVER]: 'Ván đấu đã kết thúc.'
};

/**
 * How a finished game ended. Shown above the numbers, because a forfeit's
 * numbers are not its verdict.
 * @type {Record<number, string>}
 */
export const endReasonMessages = {
	[GameEndReason.UNSPECIFIED]: '',
	[GameEndReason.BOTH_QUAN_CAPTURED]: 'Cả hai hòn quan đã bị ăn.',
	[GameEndReason.NO_SUPPLY]: 'Hết sỏi để rải lại.',
	[GameEndReason.REPETITION]: 'Thế cờ lặp lại lần thứ ba.',
	[GameEndReason.NO_PROGRESS]: '60 lượt liên tiếp không có ai ăn.',
	[GameEndReason.TURN_LIMIT]: 'Ván đã đủ 500 lượt.',
	[GameEndReason.OPPONENT_LEFT]: 'Bỏ cuộc.'
};

/**
 * ServerError.code is a UI key, so this is where those keys become sentences.
 * An unknown code falls back to `errorFallback` rather than showing the raw
 * key: a key leaking into the UI is a bug, not a message.
 * @type {Record<string, string>}
 */
export const errorMessages = {
	already_greeted: 'Phiên chơi đã được mở rồi.',
	already_in_a_game: 'Bạn đang trong một ván đấu. Hãy rời ván trước đã.',
	already_in_a_room: 'Bạn đang ở trong một phòng khác.',
	already_queued: 'Bạn đang chờ ghép trận rồi.',
	bad_frame: 'Máy chủ không đọc được dữ liệu gửi lên.',
	busy: 'Máy chủ đang bận. Hãy thử lại.',
	cannot_join_own_room: 'Bạn không thể vào phòng của chính mình.',
	game_in_progress: 'Ván đấu đang diễn ra.',
	game_not_started: 'Ván đấu chưa bắt đầu.',
	game_start_failed: 'Không thể bắt đầu ván đấu. Hãy thử lại.',
	handshake_required: 'Phiên chơi chưa sẵn sàng. Hãy tải lại trang.',
	internal_error: 'Máy chủ gặp lỗi và phải đóng ván này. Hãy mở ván mới.',
	must_unready_first: 'Hãy bỏ sẵn sàng trước khi rời phòng.',
	need_more_players: 'Chưa đủ người để bắt đầu.',
	not_everyone_ready: 'Đối thủ chưa sẵn sàng.',
	not_in_a_game: 'Bạn không ở trong ván đấu nào.',
	not_in_a_room: 'Bạn không ở trong phòng nào.',
	not_the_owner: 'Chỉ chủ phòng làm được việc này.',
	not_your_seat: 'Bạn không phải người chơi trong ván này.',
	owner_needs_no_ready: 'Chủ phòng không cần bấm sẵn sàng.',
	player_is_ready: 'Người chơi này đã sẵn sàng.',
	player_offline: 'Đối thủ đang mất kết nối.',
	protocol_version_mismatch: 'Phiên bản đã cũ. Hãy tải lại trang.',
	room_full: 'Phòng đã đủ người.',
	room_idle_closed: 'Phòng đã đóng vì lâu không có ai chơi.',
	room_not_found: 'Không tìm thấy phòng với mã này.',
	room_start_failed: 'Không thể mở phòng. Hãy thử lại.',
	server_full: 'Máy chủ đang quá tải. Hãy thử lại sau ít phút.',
	server_restarting: 'Máy chủ đang khởi động lại. Hãy thử lại sau giây lát.',
	session_idle: 'Đã ngắt kết nối vì để lâu không chơi. Chọn lại để tiếp tục.',
	session_not_resumable: 'Không khôi phục được ván đấu trước.',
	too_fast: 'Thao tác quá nhanh. Đợi một chút rồi thử lại.',
	too_many_attempts: 'Bạn thử vào phòng quá nhiều lần. Hãy đợi một lát.',
	too_many_rooms: 'Bạn mở phòng quá nhanh. Hãy đợi một lát.',
	unknown_difficulty: 'Độ khó không hợp lệ.',
	unknown_message: 'Máy chủ không hiểu yêu cầu này. Hãy tải lại trang.'
};

export const errorFallback = 'Đã có lỗi xảy ra. Hãy thử lại.';

/**
 * Fills `{name}` placeholders. Keeping interpolation here means a message can
 * gain a placeholder without every call site learning about it.
 * @param {string} template
 * @param {Record<string, string | number>} [values]
 * @returns {string}
 */
export function fill(template, values = {}) {
	return template.replace(/\{(\w+)\}/g, (whole, key) =>
		key in values ? String(values[key]) : whole
	);
}

/**
 * @param {number} reason - a RejectReason enum value
 * @returns {string}
 */
export function rejectMessage(reason) {
	return rejectMessages[reason] ?? rejectMessages[RejectReason.UNSPECIFIED];
}

/**
 * @param {string} code - ServerError.code
 * @returns {string}
 */
export function errorMessage(code) {
	return errorMessages[code] ?? errorFallback;
}
